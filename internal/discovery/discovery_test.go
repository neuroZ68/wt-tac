package discovery

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

func TestFindReplayDirs(t *testing.T) {
	replayDir := strings.TrimSpace(os.Getenv("WT_TEST_REPLAY_DIR"))
	if replayDir == "" {
		t.Skip("set WT_TEST_REPLAY_DIR to run local replay folder discovery test")
	}
	expected := filepath.Clean(replayDir)
	if _, err := os.Stat(expected); err != nil {
		t.Skipf("expected WarThunder replay dir not present: %s", expected)
	}
	t.Setenv("WT_REPLAY_DIR", expected)
	dirs := FindReplayDirs()
	found := false
	for _, d := range dirs {
		if strings.EqualFold(filepath.Clean(d), expected) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("FindReplayDirs() = %v, expected %q to be discovered", dirs, expected)
	}
}

func TestScanReplaysClassifiesNEAndARB(t *testing.T) {
	replayDir := strings.TrimSpace(os.Getenv("WT_TEST_REPLAY_DIR"))
	if replayDir == "" {
		t.Skip("set WT_TEST_REPLAY_DIR to run local replay scan test")
	}
	if _, err := os.Stat(replayDir); err != nil {
		t.Skipf("replay dir missing: %v", err)
	}

	cacheDir := t.TempDir()
	metas, err := ScanReplays([]string{replayDir}, cacheDir)
	if err != nil {
		t.Fatalf("ScanReplays: %v", err)
	}
	if len(metas) == 0 {
		t.Fatalf("expected non-empty replay list")
	}

	// Verify newest-first ordering.
	for i := 1; i < len(metas); i++ {
		if metas[i].ModifiedUnix > metas[i-1].ModifiedUnix {
			t.Fatalf("replays not sorted newest-first at index %d: %d > %d",
				i, metas[i].ModifiedUnix, metas[i-1].ModifiedUnix)
		}
	}

	// Verify cached .meta.json reload round-trip on newest replay.
	first := metas[0]
	cached := first
	cached.Decoded = true
	cached.Summary = &model.MiniSummary{
		Outcome: "Victory",
		Team:    1,
		Score:   4200,
	}
	raw, err := json.Marshal(cached)
	if err != nil {
		t.Fatalf("marshal cache: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, first.ID+".meta.json"), raw, 0644); err != nil {
		t.Fatalf("write cache: %v", err)
	}

	metas2, err := ScanReplays([]string{replayDir}, cacheDir)
	if err != nil {
		t.Fatalf("ScanReplays(cached): %v", err)
	}
	foundCached := false
	for _, m := range metas2 {
		if m.ID == first.ID && m.Decoded && m.Summary != nil && m.Summary.Score == 4200 {
			foundCached = true
			break
		}
	}
	if !foundCached {
		t.Errorf("expected cached summary reload for %s", first.ID)
	}
}

func TestWatcherStabilityDetection(t *testing.T) {
	replayDir := strings.TrimSpace(os.Getenv("WT_TEST_REPLAY_DIR"))
	if replayDir == "" {
		t.Skip("set WT_TEST_REPLAY_DIR to run local watcher stability test")
	}
	entries, err := os.ReadDir(replayDir)
	if err != nil {
		t.Skipf("cannot read replay dir: %v", err)
	}
	var src string
	for _, ent := range entries {
		if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".wrpl") {
			info, err := ent.Info()
			if err == nil && info.Size() > 800*1024 {
				src = filepath.Join(replayDir, ent.Name())
				break
			}
		}
	}
	if src == "" {
		t.Skip("no >=800 KB .wrpl fixture found in WT_TEST_REPLAY_DIR")
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read sample replay: %v", err)
	}

	watchDir := t.TempDir()
	w := NewWatcher([]string{watchDir}, t.TempDir())
	w.seedBaseline()

	targetFile := filepath.Join(watchDir, "new_match.wrpl")
	// Write partial file first (> 500 KB) to simulate active recording.
	if err := os.WriteFile(targetFile, data[:600*1024], 0644); err != nil {
		t.Fatalf("write partial: %v", err)
	}

	var detected []model.ReplayMeta
	t0 := time.Now()
	w.ScanOnce(t0, func(m model.ReplayMeta) { detected = append(detected, m) })
	if len(detected) != 0 {
		t.Fatalf("expected 0 detections on initial partial scan, got %d", len(detected))
	}

	// File grows before 2s passes -> should reset stability timer.
	if err := os.WriteFile(targetFile, data, 0644); err != nil {
		t.Fatalf("write full: %v", err)
	}
	w.ScanOnce(t0.Add(1*time.Second), func(m model.ReplayMeta) { detected = append(detected, m) })
	if len(detected) != 0 {
		t.Fatalf("expected 0 detections after size change, got %d", len(detected))
	}

	// Only 1.5s at final size -> still waiting for >= 2s stability.
	w.ScanOnce(t0.Add(2500*time.Millisecond), func(m model.ReplayMeta) { detected = append(detected, m) })
	if len(detected) != 0 {
		t.Fatalf("expected 0 detections before 2s stability, got %d", len(detected))
	}

	// >= 2s at final size -> detected!
	w.ScanOnce(t0.Add(3500*time.Millisecond), func(m model.ReplayMeta) { detected = append(detected, m) })
	if len(detected) != 1 {
		t.Fatalf("expected 1 detection after 2s stability, got %d", len(detected))
	}

	// Subsequent scan should not duplicate notification.
	w.ScanOnce(t0.Add(6*time.Second), func(m model.ReplayMeta) { detected = append(detected, m) })
	if len(detected) != 1 {
		t.Fatalf("expected no duplicate detection, got %d", len(detected))
	}
}

func TestLinuxAndProtonReplayDiscoveryHelpers(t *testing.T) {
	roots := steamRootsForOS("linux", "/home/pilot")
	if len(roots) < 4 {
		t.Fatalf("expected >=4 Linux Steam roots (native/flatpak/snap), got %v", roots)
	}
	hasFlatpak := false
	for _, r := range roots {
		if strings.Contains(filepath.ToSlash(r), "com.valvesoftware.Steam") {
			hasFlatpak = true
		}
	}
	if !hasFlatpak {
		t.Errorf("expected Flatpak Steam root in %v", roots)
	}

	cands := platformReplayCandidates("linux", "/home/pilot")
	hasConfig := false
	for _, c := range cands {
		if strings.HasSuffix(filepath.ToSlash(c), "/.config/WarThunder/Replays") {
			hasConfig = true
		}
	}
	if !hasConfig {
		t.Errorf("expected ~/.config/WarThunder/Replays in %v", cands)
	}

	steamCands := steamLibraryReplayCandidates("linux", "/mnt/games/SteamLibrary")
	hasProton := false
	hasLower := false
	for _, c := range steamCands {
		sl := filepath.ToSlash(c)
		if strings.Contains(sl, "compatdata/236390/pfx/drive_c/users/steamuser/AppData/Local/WarThunder/Replays") {
			hasProton = true
		}
		if strings.HasSuffix(sl, "common/War Thunder/replays") {
			hasLower = true
		}
	}
	if !hasProton || !hasLower {
		t.Errorf("expected Proton 236390 & lowercase replays paths in %v", steamCands)
	}

	// Verify VDF parser handles Unix paths cleanly
	vdf := filepath.Join(t.TempDir(), "libraryfolders.vdf")
	vdfText := "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"/home/pilot/.local/share/Steam\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"/run/media/mmcblk0p1/SteamLibrary\"\n\t}\n}\n"
	if err := os.WriteFile(vdf, []byte(vdfText), 0644); err != nil {
		t.Fatalf("write vdf: %v", err)
	}
	libs := parseSteamLibraryFolders(vdf)
	if len(libs) != 2 || libs[1] != "/run/media/mmcblk0p1/SteamLibrary" {
		t.Fatalf("parseSteamLibraryFolders(unix) = %v, want 2 libs including Steam Deck SD path", libs)
	}
}

func TestMacReplayDiscoveryHelpers(t *testing.T) {
	const inLauncher = "WarThunderLauncher.app/Contents/WarThunder.app/Contents/Resources/game/Replays"
	has := func(list []string, want string) bool {
		for _, p := range list {
			if filepath.ToSlash(p) == want {
				return true
			}
		}
		return false
	}
	if c := platformReplayCandidates("darwin", "/Users/pilot"); !has(c, "/Applications/"+inLauncher) {
		t.Errorf("standalone launcher replays missing from %v", c)
	}
	lib := "/Volumes/Games/SteamLibrary"
	want := lib + "/steamapps/common/War Thunder/" + inLauncher
	if c := steamLibraryReplayCandidates("darwin", lib); !has(c, want) {
		t.Errorf("Steam app-bundle replays missing from %v", c)
	}
	if c := steamLibraryReplayCandidates("linux", lib); has(c, want) {
		t.Errorf("macOS path offered on Linux: %v", c)
	}
}

func TestReadRegValueNative(t *testing.T) {
	if runtime.GOOS != "windows" {
		if got := readRegValue(`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName"); got != "" {
			t.Fatalf("expected empty on non-windows, got %q", got)
		}
		return
	}
	prod := readRegValue(`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "ProductName")
	if prod == "" {
		t.Fatalf("expected non-empty ProductName from native Windows registry lookup")
	}
	if missing := readRegValue(`HKLM\SOFTWARE\NonExistent_WT_TAC_Key`, "Missing"); missing != "" {
		t.Fatalf("expected empty string for missing registry key, got %q", missing)
	}
	_ = queryWindowsSteamPaths()
	_ = queryWindowsWTPaths()
}
