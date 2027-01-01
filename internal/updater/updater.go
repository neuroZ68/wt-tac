package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wttac/wt-tac/internal/macapp"
)

// ReleaseAsset describes a single downloadable file attached to a GitHub Release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubRelease struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	Body        string         `json:"body"`
	HTMLURL     string         `json:"html_url"`
	PublishedAt string         `json:"published_at"`
	Draft       bool           `json:"draft"`
	Prerelease  bool           `json:"prerelease"`
	Assets      []ReleaseAsset `json:"assets"`
}

// Status is the live JSON snapshot exposed to the desktop/web UI and WebSocket clients.
type Status struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseName     string `json:"releaseName,omitempty"`
	ReleaseNotes    string `json:"releaseNotes,omitempty"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	AssetName       string `json:"assetName,omitempty"`
	AssetURL        string `json:"assetUrl,omitempty"`
	AssetSize       int64  `json:"assetSize,omitempty"`
	InstallMode     string `json:"installMode"` // windows-installer | windows-portable | linux-appimage | linux-portable | linux-package | macos-app | macos-portable
	CanAutoInstall  bool   `json:"canAutoInstall"`
	State           string `json:"state"` // idle | checking | available | downloading | verifying | installing | restarting | up_to_date | error
	ProgressPct     int    `json:"progressPct"`
	Error           string `json:"error,omitempty"`
	CheckedAt       int64  `json:"checkedAt,omitempty"`
}

// Manager handles GitHub Releases update discovery, SHA-256 verification, and self-replacement.
type Manager struct {
	repo             string
	apiBaseURL       string // defaults to https://api.github.com; overridable in tests
	httpClient       *http.Client
	onBroadcast      func(Status)
	onRequestRestart func()
	exePathOverride  string

	mu      sync.RWMutex
	status  Status
	sumsURL string
	canAuto bool // whether this kind of install can update itself
}

// NewManager constructs an update Manager for repo ("owner/name") and currentVersion.
func NewManager(repo, currentVersion string, onBroadcast func(Status), onRequestRestart func()) *Manager {
	exe, _ := os.Executable()
	mode, canAuto := DetectInstallMode(runtime.GOOS, exe, os.Getenv("APPIMAGE"))
	return &Manager{
		repo:             strings.TrimSpace(repo),
		apiBaseURL:       "https://api.github.com",
		httpClient:       &http.Client{Timeout: 5 * time.Minute},
		onBroadcast:      onBroadcast,
		onRequestRestart: onRequestRestart,
		canAuto:          canAuto,
		status: Status{
			CurrentVersion: cleanVer(currentVersion),
			InstallMode:    mode,
			CanAutoInstall: canAuto,
			State:          "idle",
		},
	}
}

// Snapshot returns a copy of the current update Status.
func (m *Manager) Snapshot() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

func (m *Manager) setStatusLocked() {
	cp := m.status
	cb := m.onBroadcast
	if cb != nil {
		go cb(cp)
	}
}

func (m *Manager) resolvedExePath() string {
	if m.exePathOverride != "" {
		return m.exePathOverride
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if realExe, rErr := filepath.EvalSymlinks(exe); rErr == nil {
		return realExe
	}
	return exe
}

// CleanupStaleBackup removes leftover .old executables from a previous Windows self-update.
func (m *Manager) CleanupStaleBackup() {
	exe := m.resolvedExePath()
	if exe == "" {
		return
	}
	oldPath := exe + ".old"
	if st, err := os.Stat(oldPath); err == nil && !st.IsDir() {
		_ = os.Remove(oldPath)
	}
}

// DetectInstallMode determines how WT-TAC was installed and whether in-app auto-install is supported.
func DetectInstallMode(goos, exePath, appImageEnv string) (mode string, canAuto bool) {
	dir := ""
	if exePath != "" {
		dir = filepath.Dir(exePath)
	}
	switch goos {
	case "windows":
		if dir != "" {
			if st, err := os.Stat(filepath.Join(dir, "unins000.exe")); err == nil && !st.IsDir() {
				return "windows-installer", true
			}
		}
		return "windows-portable", isDirWritable(dir)
	case "linux":
		if strings.TrimSpace(appImageEnv) != "" {
			return "linux-appimage", isDirWritable(filepath.Dir(appImageEnv))
		}
		if strings.HasPrefix(exePath, "/usr/") || strings.HasPrefix(exePath, "/opt/") {
			if !isDirWritable(dir) {
				return "linux-package", false
			}
		}
		if isDirWritable(dir) {
			return "linux-portable", true
		}
		return "linux-package", false
	case "darwin":
		// The whole .app is replaced, so the folder holding it must be writable.
		if app := macapp.BundlePathOf(exePath); app != "" {
			return "macos-app", isDirWritable(filepath.Dir(app))
		}
		return "macos-portable", false
	default:
		return "portable", false
	}
}

func isDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	tmp, err := os.CreateTemp(dir, ".wttac-write-test-*")
	if err != nil {
		return false
	}
	name := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(name)
	return true
}

func cleanVer(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func parseSemverParts(v string) [3]int {
	s := cleanVer(v)
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(strings.TrimSpace(parts[i]))
		out[i] = n
	}
	return out
}

// CompareSemver returns 1 if a > b, -1 if a < b, and 0 if equal (ignoring leading 'v' and prerelease suffixes).
func CompareSemver(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

// ParseSHA256Sums parses a standard sha256sum output file into filename -> lowercase hex digest.
func ParseSHA256Sums(content string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		if len(hash) != 64 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(name)
		out[strings.ToLower(name)] = hash
	}
	return out
}

// SelectReleaseAsset chooses the best downloadable asset for the active OS, architecture, and install mode.
func SelectReleaseAsset(goos, goarch, installMode string, assets []ReleaseAsset) (asset ReleaseAsset, sumsURL string, ok bool) {
	for _, a := range assets {
		if strings.EqualFold(a.Name, "SHA256SUMS.txt") || strings.EqualFold(a.Name, "checksums.txt") {
			sumsURL = a.BrowserDownloadURL
		}
	}

	var prefs []func(nameLower string) bool
	switch installMode {
	case "windows-installer":
		prefs = []func(string) bool{
			func(n string) bool {
				return strings.Contains(n, "setup") && strings.Contains(n, "windows") && strings.Contains(n, goarch) && strings.HasSuffix(n, ".exe")
			},
			func(n string) bool {
				return strings.Contains(n, "setup") && strings.HasSuffix(n, ".exe")
			},
			func(n string) bool {
				return strings.Contains(n, "windows") && strings.Contains(n, goarch) && strings.HasSuffix(n, ".exe")
			},
		}
	case "windows-portable":
		prefs = []func(string) bool{
			func(n string) bool {
				return !strings.Contains(n, "setup") && strings.Contains(n, "windows") && strings.Contains(n, goarch) && strings.HasSuffix(n, ".exe")
			},
			func(n string) bool {
				return !strings.Contains(n, "setup") && strings.HasSuffix(n, ".exe")
			},
		}
	case "linux-appimage":
		prefs = []func(string) bool{
			func(n string) bool {
				return strings.HasSuffix(n, ".appimage") && (strings.Contains(n, "x86_64") || strings.Contains(n, "amd64"))
			},
			func(n string) bool {
				return strings.HasSuffix(n, ".appimage")
			},
		}
	case "linux-portable":
		prefs = []func(string) bool{
			func(n string) bool {
				return n == fmt.Sprintf("wt-tac-linux-%s", goarch)
			},
			func(n string) bool {
				return strings.Contains(n, "linux") && strings.Contains(n, goarch) && !strings.HasSuffix(n, ".tar.gz") && !strings.HasSuffix(n, ".deb") && !strings.HasSuffix(n, ".rpm") && !strings.HasSuffix(n, ".zst") && !strings.HasSuffix(n, ".appimage")
			},
		}
	case "macos-app", "macos-portable":
		prefs = []func(string) bool{
			func(n string) bool {
				return strings.Contains(n, "macos") && strings.HasSuffix(n, ".zip") &&
					(strings.Contains(n, goarch) || strings.Contains(n, "universal"))
			},
		}
	default:
		prefs = []func(string) bool{
			func(n string) bool { return strings.HasSuffix(n, ".appimage") },
			func(n string) bool { return strings.HasSuffix(n, ".deb") },
		}
	}

	for _, match := range prefs {
		for _, a := range assets {
			if match(strings.ToLower(a.Name)) {
				return a, sumsURL, true
			}
		}
	}
	return ReleaseAsset{}, sumsURL, false
}

// CheckNow queries the GitHub Releases API for the latest published version.
func (m *Manager) CheckNow(ctx context.Context) (Status, error) {
	if m.repo == "" {
		return m.Snapshot(), fmt.Errorf("update repository not configured")
	}

	m.mu.Lock()
	m.status.State = "checking"
	m.status.Error = ""
	m.setStatusLocked()
	m.mu.Unlock()

	url := strings.TrimRight(m.apiBaseURL, "/") + "/repos/" + m.repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return m.failCheck(err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "wt-tac-updater/"+m.status.CurrentVersion)

	checkClient := &http.Client{Timeout: 15 * time.Second}
	resp, err := checkClient.Do(req)
	if err != nil {
		return m.failCheck(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return m.failCheck(fmt.Errorf("GitHub API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&rel); err != nil {
		return m.failCheck(err)
	}

	latest := cleanVer(rel.TagName)
	avail := CompareSemver(latest, m.status.CurrentVersion) > 0

	m.mu.Lock()
	mode := m.status.InstallMode
	canAuto := m.canAuto
	asset, sumsURL, found := SelectReleaseAsset(runtime.GOOS, runtime.GOARCH, mode, rel.Assets)
	if !found {
		canAuto = false
	}
	m.sumsURL = sumsURL
	m.status.LatestVersion = latest
	m.status.UpdateAvailable = avail
	m.status.ReleaseName = rel.Name
	m.status.ReleaseNotes = rel.Body
	m.status.ReleaseURL = rel.HTMLURL
	m.status.PublishedAt = rel.PublishedAt
	m.status.AssetName = asset.Name
	m.status.AssetURL = asset.BrowserDownloadURL
	m.status.AssetSize = asset.Size
	m.status.CanAutoInstall = canAuto && avail && found
	m.status.ProgressPct = 0
	m.status.CheckedAt = time.Now().UnixMilli()
	m.status.Error = ""
	if avail {
		m.status.State = "available"
	} else {
		m.status.State = "up_to_date"
	}
	snap := m.status
	m.setStatusLocked()
	m.mu.Unlock()
	return snap, nil
}

func (m *Manager) failCheck(err error) (Status, error) {
	m.mu.Lock()
	m.status.State = "error"
	m.status.Error = err.Error()
	m.status.CheckedAt = time.Now().UnixMilli()
	snap := m.status
	m.setStatusLocked()
	m.mu.Unlock()
	return snap, err
}

// ApplyUpdate downloads the latest release asset, verifies SHA-256 against SHA256SUMS.txt,
// installs or replaces the running binary/AppImage, and requests a clean restart.
func (m *Manager) ApplyUpdate(ctx context.Context) error {
	m.mu.RLock()
	st := m.status
	sumsURL := m.sumsURL
	m.mu.RUnlock()

	if !st.UpdateAvailable || st.AssetURL == "" {
		return fmt.Errorf("no downloadable update is currently available")
	}
	if !st.CanAutoInstall {
		return fmt.Errorf("auto-install is not supported for install mode %q; download from %s", st.InstallMode, st.ReleaseURL)
	}
	if st.State == "downloading" || st.State == "verifying" || st.State == "installing" {
		return fmt.Errorf("update is already in progress")
	}

	fail := func(err error) error {
		m.mu.Lock()
		m.status.State = "error"
		m.status.Error = err.Error()
		m.setStatusLocked()
		m.mu.Unlock()
		return err
	}

	m.mu.Lock()
	m.status.State = "downloading"
	m.status.ProgressPct = 0
	m.status.Error = ""
	m.setStatusLocked()
	m.mu.Unlock()

	// 1. Download asset into a temp file
	tmpFile, err := os.CreateTemp("", "wt-tac-update-*-"+filepath.Base(st.AssetName))
	if err != nil {
		return fail(err)
	}
	tmpPath := tmpFile.Name()
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, st.AssetURL, nil)
	if err != nil {
		_ = tmpFile.Close()
		return fail(err)
	}
	req.Header.Set("User-Agent", "wt-tac-updater/"+st.CurrentVersion)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		_ = tmpFile.Close()
		return fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		_ = tmpFile.Close()
		return fail(fmt.Errorf("download failed with HTTP %d", resp.StatusCode))
	}

	total := st.AssetSize
	if resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	hasher := sha256.New()
	var written int64
	lastPct := -1
	buf := make([]byte, 64*1024)
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := tmpFile.Write(buf[:n]); wErr != nil {
				_ = tmpFile.Close()
				return fail(wErr)
			}
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
			if total > 0 {
				pct := int((written * 100) / total)
				if pct > 100 {
					pct = 100
				}
				if pct != lastPct && (pct-lastPct >= 3 || pct == 100) {
					lastPct = pct
					m.mu.Lock()
					m.status.ProgressPct = pct
					m.setStatusLocked()
					m.mu.Unlock()
				}
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = tmpFile.Close()
			return fail(rErr)
		}
	}
	if err := tmpFile.Close(); err != nil {
		return fail(err)
	}
	gotHash := hex.EncodeToString(hasher.Sum(nil))

	if st.InstallMode == "macos-app" && sumsURL == "" {
		return fail(fmt.Errorf("release has no SHA256SUMS.txt, so the update can't be checked"))
	}

	// 2. Verify SHA-256 checksum when SHA256SUMS.txt is published in the release
	if sumsURL != "" {
		m.mu.Lock()
		m.status.State = "verifying"
		m.status.ProgressPct = 100
		m.setStatusLocked()
		m.mu.Unlock()

		expected, err := m.fetchExpectedHash(ctx, sumsURL, st.AssetName)
		if err != nil {
			return fail(fmt.Errorf("checksum verification error: %w", err))
		}
		if expected == "" && st.InstallMode == "macos-app" {
			return fail(fmt.Errorf("SHA256SUMS.txt does not list %s, so the update can't be checked", st.AssetName))
		}
		if expected != "" && !strings.EqualFold(expected, gotHash) {
			return fail(fmt.Errorf("SHA-256 mismatch for %s (got %s, expected %s) — update aborted", st.AssetName, gotHash[:12], expected[:12]))
		}
	}

	// 3. Install update according to install mode
	m.mu.Lock()
	m.status.State = "installing"
	m.status.ProgressPct = 100
	m.setStatusLocked()
	m.mu.Unlock()

	if st.InstallMode == "windows-installer" {
		keepTmp = true
		cmd := exec.Command(tmpPath, "/VERYSILENT", "/CLOSEAPPLICATIONS", "/RESTARTAPPLICATIONS")
		if err := cmd.Start(); err != nil {
			return fail(fmt.Errorf("failed to launch installer: %w", err))
		}
		m.mu.Lock()
		m.status.State = "restarting"
		m.setStatusLocked()
		m.mu.Unlock()
		if m.onRequestRestart != nil {
			go func() {
				time.Sleep(800 * time.Millisecond)
				m.onRequestRestart()
			}()
		}
		return nil
	}

	if st.InstallMode == "macos-app" {
		app := macapp.BundlePathOf(m.resolvedExePath())
		if app == "" {
			return fail(fmt.Errorf("cannot determine the WT-TAC.app to update"))
		}
		if err := installMacApp(tmpPath, app); err != nil {
			return fail(err)
		}
		// From the command line there is no app of ours to restart, only possibly someone else's window.
		if m.onRequestRestart != nil {
			if err := macapp.RelaunchAfterExit(app, os.Args[1:]...); err != nil {
				return fail(fmt.Errorf("updated successfully, please restart manually: %w", err))
			}
		}
		m.mu.Lock()
		m.status.State = "restarting"
		m.setStatusLocked()
		m.mu.Unlock()
		if m.onRequestRestart != nil {
			go func() {
				time.Sleep(500 * time.Millisecond)
				m.onRequestRestart()
			}()
		}
		return nil
	}

	// Atomic binary / AppImage replacement
	targetPath := m.resolvedExePath()
	if st.InstallMode == "linux-appimage" {
		if ai := strings.TrimSpace(os.Getenv("APPIMAGE")); ai != "" {
			targetPath = ai
		}
	}
	if targetPath == "" {
		return fail(fmt.Errorf("cannot determine target executable path"))
	}

	if err := replaceBinaryFile(tmpPath, targetPath); err != nil {
		return fail(err)
	}

	m.mu.Lock()
	m.status.State = "restarting"
	m.setStatusLocked()
	m.mu.Unlock()

	// Spawn updated executable with same args and trigger clean exit of old process
	relaunch := exec.Command(targetPath, os.Args[1:]...)
	if err := relaunch.Start(); err != nil {
		return fail(fmt.Errorf("updated successfully, please restart manually: %w", err))
	}
	if m.onRequestRestart != nil {
		go func() {
			time.Sleep(500 * time.Millisecond)
			m.onRequestRestart()
		}()
	}
	return nil
}

func (m *Manager) fetchExpectedHash(ctx context.Context, sumsURL, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "wt-tac-updater/"+m.status.CurrentVersion)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d fetching SHA256SUMS.txt", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", err
	}
	sums := ParseSHA256Sums(string(raw))
	return sums[strings.ToLower(filepath.Base(assetName))], nil
}

func replaceBinaryFile(srcTmp, targetPath string) error {
	targetDir := filepath.Dir(targetPath)
	stagePath := filepath.Join(targetDir, ".wt-tac-update.new")
	_ = os.Remove(stagePath)

	in, err := os.Open(srcTmp)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		_ = in.Close()
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = in.Close()
		_ = out.Close()
		_ = os.Remove(stagePath)
		return err
	}
	_ = in.Close()
	if err := out.Close(); err != nil {
		_ = os.Remove(stagePath)
		return err
	}

	if runtime.GOOS == "windows" {
		backupPath := targetPath + ".old"
		_ = os.Remove(backupPath)
		if err := os.Rename(targetPath, backupPath); err != nil {
			_ = os.Remove(stagePath)
			return fmt.Errorf("cannot swap running executable: %w", err)
		}
		if err := os.Rename(stagePath, targetPath); err != nil {
			_ = os.Rename(backupPath, targetPath)
			_ = os.Remove(stagePath)
			return fmt.Errorf("cannot move new executable into place: %w", err)
		}
		return nil
	}

	if err := os.Chmod(stagePath, 0o755); err != nil {
		_ = os.Remove(stagePath)
		return err
	}
	if err := os.Rename(stagePath, targetPath); err != nil {
		_ = os.Remove(stagePath)
		return err
	}
	return nil
}
