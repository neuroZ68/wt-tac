package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.0", "1.1.0", 1},
		{"v1.2.0", "1.2.0", 0},
		{"1.1.9", "1.2.0", -1},
		{"2.0.0", "1.99.99", 1},
		{"1.2.0-beta.1", "1.2.0", 0},
		{"1.2", "1.2.0", 0},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseSHA256SumsAndAssetSelection(t *testing.T) {
	raw := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  wt-tac-windows-amd64.exe\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb *WT-TAC-v1.2.0-x86_64.AppImage\n"
	sums := ParseSHA256Sums(raw)
	if sums["wt-tac-windows-amd64.exe"] != strings.Repeat("a", 64) {
		t.Fatalf("unexpected windows hash: %+v", sums)
	}
	if sums["wt-tac-v1.2.0-x86_64.appimage"] != strings.Repeat("b", 64) {
		t.Fatalf("unexpected appimage hash: %+v", sums)
	}

	assets := []ReleaseAsset{
		{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example/SHA256SUMS.txt"},
		{Name: "WT-TAC-Setup-1.2.0-windows-amd64.exe", BrowserDownloadURL: "https://example/setup.exe"},
		{Name: "wt-tac-windows-amd64.exe", BrowserDownloadURL: "https://example/portable.exe"},
		{Name: "WT-TAC-v1.2.0-x86_64.AppImage", BrowserDownloadURL: "https://example/app.AppImage"},
		{Name: "wt-tac-linux-amd64", BrowserDownloadURL: "https://example/linux-bin"},
		{Name: "wt-tac_1.2.0_amd64.deb", BrowserDownloadURL: "https://example/pkg.deb"},
	}

	a, su, ok := SelectReleaseAsset("windows", "amd64", "windows-installer", assets)
	if !ok || !strings.Contains(a.Name, "Setup") || su == "" {
		t.Fatalf("expected Setup exe for windows-installer, got %+v ok=%v sums=%q", a, ok, su)
	}
	a, _, ok = SelectReleaseAsset("windows", "amd64", "windows-portable", assets)
	if !ok || a.Name != "wt-tac-windows-amd64.exe" {
		t.Fatalf("expected portable exe for windows-portable, got %+v", a)
	}
	a, _, ok = SelectReleaseAsset("linux", "amd64", "linux-appimage", assets)
	if !ok || !strings.HasSuffix(a.Name, ".AppImage") {
		t.Fatalf("expected AppImage for linux-appimage, got %+v", a)
	}
	a, _, ok = SelectReleaseAsset("linux", "amd64", "linux-portable", assets)
	if !ok || a.Name != "wt-tac-linux-amd64" {
		t.Fatalf("expected raw binary for linux-portable, got %+v", a)
	}
	for _, mode := range []string{"macos-app", "macos-portable"} {
		if a, _, ok = SelectReleaseAsset("darwin", "arm64", mode, assets); ok {
			t.Fatalf("%s must not be offered a Windows/Linux asset, got %+v", mode, a)
		}
	}
	mac := append(assets, ReleaseAsset{Name: "WT-TAC-v1.2.0-macos-arm64.zip"})
	a, _, ok = SelectReleaseAsset("darwin", "arm64", "macos-app", mac)
	if !ok || a.Name != "WT-TAC-v1.2.0-macos-arm64.zip" {
		t.Fatalf("expected macOS zip for macos-app, got %+v", a)
	}
}

func TestDetectInstallModeMacOS(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		exe, mode string
		canAuto   bool
	}{
		{dir + "/WT-TAC.app/Contents/MacOS/wt-tac", "macos-app", true},
		{dir + "/missing/WT-TAC.app/Contents/MacOS/wt-tac", "macos-app", false},
		{dir + "/wt-tac-darwin-arm64", "macos-portable", false},
	}
	for _, tc := range cases {
		if mode, canAuto := DetectInstallMode("darwin", tc.exe, ""); mode != tc.mode || canAuto != tc.canAuto {
			t.Errorf("DetectInstallMode(%q) = %q, %v; want %q, %v", tc.exe, mode, canAuto, tc.mode, tc.canAuto)
		}
	}
}

func TestCheckNowAndChecksumMismatchAbortsSafely(t *testing.T) {
	payload := []byte("fake-new-binary-contents")
	sumBytes := sha256.Sum256(payload)
	validHash := hex.EncodeToString(sumBytes[:])
	badHash := strings.Repeat("0", 64)
	useBad := true

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/wt-tac/releases/latest":
			_ = json.NewEncoder(w).Encode(githubRelease{
				TagName: "v9.9.9",
				Name:    "WT-TAC v9.9.9",
				Body:    "Test release",
				HTMLURL: ts.URL + "/releases/v9.9.9",
				Assets: []ReleaseAsset{
					{Name: "wt-tac-windows-amd64.exe", BrowserDownloadURL: ts.URL + "/dl/win.exe", Size: int64(len(payload))},
					{Name: "wt-tac-linux-amd64", BrowserDownloadURL: ts.URL + "/dl/linux", Size: int64(len(payload))},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: ts.URL + "/dl/SHA256SUMS.txt"},
				},
			})
		case "/dl/win.exe", "/dl/linux":
			_, _ = w.Write(payload)
		case "/dl/SHA256SUMS.txt":
			h := validHash
			if useBad {
				h = badHash
			}
			_, _ = fmt.Fprintf(w, "%s  wt-tac-windows-amd64.exe\n%s  wt-tac-linux-amd64\n", h, h)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	tmpDir := t.TempDir()
	fakeExe := filepath.Join(tmpDir, "wt-tac-fake.exe")
	origData := []byte("original-exe-do-not-corrupt")
	if err := os.WriteFile(fakeExe, origData, 0o755); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager("owner/wt-tac", "1.2.0", nil, nil)
	mgr.apiBaseURL = ts.URL
	mgr.exePathOverride = fakeExe
	mgr.status.InstallMode = "windows-portable"
	mgr.canAuto = true

	// A check that finds nothing new must not stop a later update from installing.
	mgr.status.CurrentVersion = "9.9.9"
	if st, err := mgr.CheckNow(context.Background()); err != nil || st.UpdateAvailable || st.CanAutoInstall {
		t.Fatalf("unexpected up-to-date check: %+v, %v", st, err)
	}
	mgr.status.CurrentVersion = "1.2.0"

	st, err := mgr.CheckNow(context.Background())
	if err != nil {
		t.Fatalf("CheckNow failed: %v", err)
	}
	if !st.UpdateAvailable || st.LatestVersion != "9.9.9" || !st.CanAutoInstall {
		t.Fatalf("unexpected status: %+v", st)
	}

	// Tampered hash MUST abort without touching the running binary
	if err := mgr.ApplyUpdate(context.Background()); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error, got: %v", err)
	}
	after, _ := os.ReadFile(fakeExe)
	if string(after) != string(origData) {
		t.Fatalf("original executable was modified on checksum mismatch!")
	}
}
