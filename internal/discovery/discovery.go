package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl"
	"github.com/wttac/wt-tac/internal/model"
)

var (
	vdfPathRe     = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	nonSafeIDRe   = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	multiUnderRe  = regexp.MustCompile(`_+`)
	minReplaySize = int64(500 * 1024)
)

// FindReplayDirs discovers existing readable War Thunder Replays directories
// across env vars, standard user folders, Steam libraries, Windows registry, and
// common drive root paths.
func FindReplayDirs() []string {
	var candidates []string

	if envDir := strings.TrimSpace(os.Getenv("WT_REPLAY_DIR")); envDir != "" {
		for _, part := range filepath.SplitList(envDir) {
			if p := strings.TrimSpace(part); p != "" {
				candidates = append(candidates, p)
			}
		}
	}

	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		candidates = append(candidates, filepath.Join(localAppData, "WarThunder", "Replays"))
	}
	if userProfile := strings.TrimSpace(os.Getenv("USERPROFILE")); userProfile != "" {
		candidates = append(candidates,
			filepath.Join(userProfile, "AppData", "Local", "WarThunder", "Replays"),
			filepath.Join(userProfile, "Documents", "My Games", "WarThunder", "Replays"),
		)
	}
	home, _ := os.UserHomeDir()
	candidates = append(candidates, platformReplayCandidates(runtime.GOOS, home)...)

	// Steam installations & libraryfolders.vdf (Windows, Linux native/Flatpak/Snap/Proton, macOS)
	steamRoots := steamRootsForOS(runtime.GOOS, home)
	if runtime.GOOS == "windows" {
		for _, regRoot := range queryWindowsSteamPaths() {
			steamRoots = append(steamRoots, regRoot)
		}
		for _, wtRoot := range queryWindowsWTPaths() {
			candidates = append(candidates, filepath.Join(wtRoot, "Replays"))
		}
	}
	for _, steamRoot := range dedupStrings(steamRoots) {
		vdfPath := filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf")
		libs := append([]string{steamRoot}, parseSteamLibraryFolders(vdfPath)...)
		for _, libPath := range dedupStrings(libs) {
			candidates = append(candidates, steamLibraryReplayCandidates(runtime.GOOS, libPath)...)
		}
	}

	// Common root paths on C:..R:
	if runtime.GOOS == "windows" {
		for drv := 'C'; drv <= 'R'; drv++ {
			root := fmt.Sprintf(`%c:\`, drv)
			if _, err := os.Stat(root); err != nil {
				continue
			}
			candidates = append(candidates,
				filepath.Join(root, "WarThunder", "Replays"),
				filepath.Join(root, "War Thunder", "Replays"),
				filepath.Join(root, "Games", "WarThunder", "Replays"),
				filepath.Join(root, "Games", "War Thunder", "Replays"),
				filepath.Join(root, "SteamLibrary", "steamapps", "common", "War Thunder", "Replays"),
			)
		}
	}

	return filterReadableDirs(candidates)
}

// FindWarThunderInstallDirs discovers War Thunder game installation directories
// containing char.vromfs.bin and lang.vromfs.bin.
func FindWarThunderInstallDirs() []string {
	var candidates []string

	if envDir := strings.TrimSpace(os.Getenv("WT_INSTALL_DIR")); envDir != "" {
		for _, part := range filepath.SplitList(envDir) {
			if p := strings.TrimSpace(part); p != "" {
				candidates = append(candidates, p)
			}
		}
	}

	// Parent directories of discovered replay folders
	for _, rdir := range FindReplayDirs() {
		candidates = append(candidates, filepath.Dir(rdir))
	}

	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		candidates = append(candidates, filepath.Join(localAppData, "WarThunder"))
	}
	if userProfile := strings.TrimSpace(os.Getenv("USERPROFILE")); userProfile != "" {
		candidates = append(candidates, filepath.Join(userProfile, "AppData", "Local", "WarThunder"))
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		candidates = append(candidates,
			filepath.Join(home, "AppData", "Local", "WarThunder"),
			filepath.Join(home, "WarThunder"),
			filepath.Join(home, "Games", "WarThunder"),
		)
		if runtime.GOOS == "darwin" {
			candidates = append(candidates, macStandaloneGameDirs(home)...)
		}
	}

	steamRoots := steamRootsForOS(runtime.GOOS, home)
	if runtime.GOOS == "windows" {
		steamRoots = append(steamRoots, queryWindowsSteamPaths()...)
		candidates = append(candidates, queryWindowsWTPaths()...)
	}
	for _, steamRoot := range dedupStrings(steamRoots) {
		vdfPath := filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf")
		libs := append([]string{steamRoot}, parseSteamLibraryFolders(vdfPath)...)
		for _, libPath := range dedupStrings(libs) {
			candidates = append(candidates,
				filepath.Join(libPath, "steamapps", "common", "War Thunder"),
				filepath.Join(libPath, "steamapps", "common", "WarThunder"),
			)
			if runtime.GOOS == "darwin" {
				candidates = append(candidates, macGameDirs(filepath.Join(libPath, "steamapps", "common", "War Thunder"))...)
			}
		}
	}

	if runtime.GOOS == "windows" {
		for drv := 'C'; drv <= 'R'; drv++ {
			root := fmt.Sprintf(`%c:\`, drv)
			if _, err := os.Stat(root); err != nil {
				continue
			}
			candidates = append(candidates,
				filepath.Join(root, "WarThunder"),
				filepath.Join(root, "War Thunder"),
				filepath.Join(root, "Games", "WarThunder"),
				filepath.Join(root, "Games", "War Thunder"),
				filepath.Join(root, "SteamLibrary", "steamapps", "common", "War Thunder"),
			)
		}
	}

	var valid []string
	for _, dir := range dedupStrings(candidates) {
		if _, err := os.Stat(filepath.Join(dir, "char.vromfs.bin")); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "lang.vromfs.bin")); err != nil {
			continue
		}
		valid = append(valid, dir)
	}
	return valid
}

func steamRootsForOS(goos, home string) []string {
	switch goos {
	case "windows":
		return []string{
			`C:\Program Files (x86)\Steam`,
			`C:\Program Files\Steam`,
		}
	case "darwin":
		if home == "" {
			return nil
		}
		return []string{
			filepath.Join(home, "Library", "Application Support", "Steam"),
		}
	default: // linux & unix (native Steam, Debian Steam, Flatpak, Snap, Steam Deck)
		if home == "" {
			return nil
		}
		return []string{
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".steam", "debian-installation"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".steam", "steam"),
			filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
		}
	}
}

func platformReplayCandidates(goos, home string) []string {
	if home == "" {
		return nil
	}
	switch goos {
	case "windows":
		return []string{
			filepath.Join(home, "AppData", "Local", "WarThunder", "Replays"),
			filepath.Join(home, "Documents", "My Games", "WarThunder", "Replays"),
		}
	case "darwin":
		out := []string{
			filepath.Join(home, "My Games", "WarThunder", "Replays"),
			filepath.Join(home, "Documents", "My Games", "WarThunder", "Replays"),
			filepath.Join(home, "Library", "Application Support", "WarThunder", "Replays"),
		}
		for _, game := range macStandaloneGameDirs(home) {
			out = append(out, filepath.Join(game, "Replays"))
		}
		return out
	default: // linux (native launcher, XDG config/data, Lutris/Games)
		return []string{
			filepath.Join(home, ".config", "WarThunder", "Replays"),
			filepath.Join(home, ".config", "WarThunder", "replays"),
			filepath.Join(home, ".local", "share", "WarThunder", "Replays"),
			filepath.Join(home, ".local", "share", "WarThunder", "replays"),
			filepath.Join(home, "WarThunder", "Replays"),
			filepath.Join(home, "WarThunder", "replays"),
			filepath.Join(home, "Games", "WarThunder", "Replays"),
			filepath.Join(home, "Games", "WarThunder", "replays"),
		}
	}
}

// macGameDirs lists where the macOS build keeps its game files, given the folder that holds the
// app. The game app is nested inside the launcher app, and replays are written into it.
func macGameDirs(parent string) []string {
	game := filepath.Join("WarThunder.app", "Contents", "Resources", "game")
	return []string{
		filepath.Join(parent, "WarThunderLauncher.app", "Contents", game),
		filepath.Join(parent, game),
	}
}

func macStandaloneGameDirs(home string) []string {
	return append(macGameDirs("/Applications"), macGameDirs(filepath.Join(home, "Applications"))...)
}

func steamLibraryReplayCandidates(goos, libPath string) []string {
	out := []string{
		filepath.Join(libPath, "steamapps", "common", "War Thunder", "Replays"),
		filepath.Join(libPath, "steamapps", "common", "WarThunder", "Replays"),
	}
	if goos == "darwin" {
		for _, game := range macGameDirs(filepath.Join(libPath, "steamapps", "common", "War Thunder")) {
			out = append(out, filepath.Join(game, "Replays"))
		}
	}
	if goos != "windows" {
		// Case-sensitive Linux/macOS filesystems + Proton Wine prefix (AppID 236390)
		out = append(out,
			filepath.Join(libPath, "steamapps", "common", "War Thunder", "replays"),
			filepath.Join(libPath, "steamapps", "common", "WarThunder", "replays"),
			filepath.Join(libPath, "steamapps", "compatdata", "236390", "pfx", "drive_c", "users", "steamuser", "AppData", "Local", "WarThunder", "Replays"),
			filepath.Join(libPath, "steamapps", "compatdata", "236390", "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "WarThunder", "Replays"),
		)
	}
	return out
}

func parseSteamLibraryFolders(vdfPath string) []string {
	data, err := os.ReadFile(vdfPath)
	if err != nil {
		return nil
	}
	matches := vdfPathRe.FindAllSubmatch(data, -1)
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		p := strings.ReplaceAll(string(m[1]), `\\`, `\`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

var (
	winSteamPathsOnce  sync.Once
	winSteamPathsCache []string
	winWTPathsOnce     sync.Once
	winWTPathsCache    []string
)

func queryWindowsSteamPaths() []string {
	winSteamPathsOnce.Do(func() {
		queries := [][2]string{
			{`HKCU\Software\Valve\Steam`, "SteamPath"},
			{`HKLM\SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"},
			{`HKLM\SOFTWARE\Valve\Steam`, "InstallPath"},
		}
		for _, q := range queries {
			if val := readRegValue(q[0], q[1]); val != "" {
				winSteamPathsCache = append(winSteamPathsCache, filepath.FromSlash(val))
			}
		}
	})
	return append([]string(nil), winSteamPathsCache...)
}

func queryWindowsWTPaths() []string {
	winWTPathsOnce.Do(func() {
		queries := [][2]string{
			{`HKCU\Software\Gaijin\WarThunder`, "InstallPath"},
			{`HKCU\Software\Gaijin\WarThunder`, "Dir"},
			{`HKLM\SOFTWARE\WOW6432Node\Gaijin\WarThunder`, "InstallPath"},
			{`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\WarThunder`, "InstallLocation"},
			{`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\War Thunder`, "InstallLocation"},
		}
		for _, q := range queries {
			if val := readRegValue(q[0], q[1]); val != "" {
				winWTPathsCache = append(winWTPathsCache, filepath.FromSlash(val))
			}
		}
	})
	return append([]string(nil), winWTPathsCache...)
}

func dedupStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	var out []string
	for _, s := range in {
		clean := filepath.Clean(strings.TrimSpace(s))
		if clean == "." || clean == "" {
			continue
		}
		key := clean
		if runtime.GOOS == "windows" {
			key = strings.ToLower(clean)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func filterReadableDirs(candidates []string) []string {
	var valid []string
	for _, dir := range dedupStrings(candidates) {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		_, readErr := f.Readdirnames(1)
		_ = f.Close()
		if readErr != nil && readErr.Error() != "EOF" {
			// Empty directory returns io.EOF, which is still readable.
			if !strings.Contains(readErr.Error(), "EOF") {
				continue
			}
		}
		valid = append(valid, dir)
	}
	return valid
}

// ScanReplays scans all discovered and extraDirs for .wrpl files, reads
// headers/results metadata (without decompressing packet streams), checks
// <cacheDir>/<id>.meta.json, and returns results sorted newest-first.
func ScanReplays(extraDirs []string, cacheDir string) ([]model.ReplayMeta, error) {
	dirs := FindReplayDirs()
	dirs = append(dirs, filterReadableDirs(extraDirs)...)
	dirs = filterReadableDirs(dirs)

	type fileEntry struct {
		path string
		info fs.FileInfo
	}
	var files []fileEntry
	seenFiles := map[string]struct{}{}

	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".wrpl") {
				return nil
			}
			key := path
			if runtime.GOOS == "windows" {
				key = strings.ToLower(path)
			}
			if _, ok := seenFiles[key]; ok {
				return nil
			}
			seenFiles[key] = struct{}{}
			info, statErr := d.Info()
			if statErr != nil || info.Size() < 1234 {
				return nil
			}
			files = append(files, fileEntry{path: path, info: info})
			return nil
		})
	}

	slices.SortFunc(files, func(a, b fileEntry) int {
		at := a.info.ModTime().UnixNano()
		bt := b.info.ModTime().UnixNano()
		if at != bt {
			if bt > at {
				return 1
			}
			return -1
		}
		return strings.Compare(b.info.Name(), a.info.Name())
	})

	metas := make([]model.ReplayMeta, 0, len(files))
	for _, fe := range files {
		meta, err := ExtractReplayMeta(fe.path, fe.info, cacheDir)
		if err != nil {
			continue
		}
		metas = append(metas, meta)
	}
	return metas, nil
}

// ExtractReplayMeta reads the WRPL header and Results BLK (skipping packet
// decompression) and enriches from <cacheDir>/<id>.meta.json when present.
func ExtractReplayMeta(filePath string, info fs.FileInfo, cacheDir string) (model.ReplayMeta, error) {
	if info == nil {
		var err error
		info, err = os.Stat(filePath)
		if err != nil {
			return model.ReplayMeta{}, err
		}
	}
	f, err := os.Open(filePath)
	if err != nil {
		return model.ReplayMeta{}, err
	}
	defer f.Close()

	rpl, err := wrpl.OpenReplay(f, false, false, true)
	if err != nil {
		return model.ReplayMeta{}, err
	}
	defer rpl.Close()

	h := rpl.Header
	level := cstr(h.Raw_Level[:])
	levelSettings := cstr(h.Raw_LevelSettings[:])
	battleType := cstr(h.Raw_BattleType[:])
	locName := cstr(h.Raw_LocName[:])

	sessionHex := h.SessionHEX()
	fileName := filepath.Base(filePath)
	id := BuildReplayID(sessionHex, fileName)

	gameType := ClassifyGameType(level, levelSettings, battleType, locName)
	isMirror := strings.Contains(strings.ToLower(battleType+" "+levelSettings), "mirror")
	mapID := DeriveMapID(level, battleType)
	mapLabel := FormatMapLabel(mapID)

	var author string
	if len(rpl.Results) > 0 {
		if resultsBlk, parseErr := wrpl.ParseBlk(rpl.Results); parseErr == nil {
			if a, ok := resultsBlk["author"].(string); ok {
				author = a
			}
		}
	}

	meta := model.ReplayMeta{
		ID:            id,
		FileName:      fileName,
		FilePath:      filePath,
		FileSizeMB:    math.Round(float64(info.Size())/(1024*1024)*100) / 100,
		ModifiedUnix:  info.ModTime().Unix(),
		ModifiedLocal: info.ModTime().Local().Format("2006-01-02 15:04:05"),
		SessionHex:    sessionHex,
		GameType:      gameType,
		IsMirror:      isMirror,
		Level:         level,
		MapID:         mapID,
		MapLabel:      mapLabel,
		BattleType:    battleType,
		Author:        author,
	}

	if cacheDir != "" {
		metaCachePath := filepath.Join(cacheDir, id+".meta.json")
		if raw, err := os.ReadFile(metaCachePath); err == nil {
			var cached model.ReplayMeta
			if json.Unmarshal(raw, &cached) == nil && cached.Summary != nil {
				meta.Decoded = true
				meta.Summary = cached.Summary
				meta.AIStatus = cached.AIStatus
				meta.AIGrade = cached.AIGrade
				meta.AIHeadline = cached.AIHeadline
				meta.AIUpdatedAt = cached.AIUpdatedAt
			}
		}
		aiPath := filepath.Join(cacheDir, id+".ai.json")
		if raw, err := os.ReadFile(aiPath); err == nil {
			var ai struct {
				Grade       string `json:"grade"`
				Headline    string `json:"headline"`
				GeneratedAt int64  `json:"generatedAt"`
			}
			if json.Unmarshal(raw, &ai) == nil {
				meta.AIStatus = "analyzed"
				meta.AIGrade = ai.Grade
				meta.AIHeadline = ai.Headline
				meta.AIUpdatedAt = ai.GeneratedAt
			}
		}
	}

	return meta, nil
}

// BuildReplayID constructs a deterministic filename-safe ID from sessionHex and filename.
func BuildReplayID(sessionHex, fileName string) string {
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	base = strings.TrimPrefix(base, "#")
	sanitized := nonSafeIDRe.ReplaceAllString(base, "_")
	sanitized = multiUnderRe.ReplaceAllString(sanitized, "_")
	sanitized = strings.Trim(sanitized, "._-")
	if sanitized == "" {
		sanitized = "replay"
	}
	if sessionHex != "" && sessionHex != "0000000000000000" {
		return sessionHex + "_" + sanitized
	}
	return sanitized
}

// ClassifyGameType categorizes a replay into nuclear_escalation, air_rb, or other.
func ClassifyGameType(level, levelSettings, battleType, locName string) model.GameModeType {
	combined := strings.ToLower(levelSettings + " " + battleType + " " + locName)
	lvlLow := strings.ToLower(level)

	if strings.Contains(combined, "nuclear_escalation") {
		return model.ModeNuclearEscalation
	}
	if strings.Contains(combined, "cta/planes") ||
		strings.Contains(combined, "_bfd") ||
		strings.Contains(combined, "afdn") ||
		strings.Contains(combined, "air_rb") ||
		strings.Contains(combined, "ec_bfd") ||
		(strings.HasPrefix(lvlLow, "levels/air_") && !strings.Contains(combined, "tank") && !strings.Contains(combined, "naval")) {
		return model.ModeAirRB
	}
	return model.ModeOther
}

// DeriveMapID extracts canonical map IDs (city, archipelago, kamchatka, northern_islands)
// or strips levels/*.bin into a clean map identifier such as air_vietnam.
func DeriveMapID(level, battleType string) string {
	combined := strings.ToLower(level + " " + battleType)
	switch {
	case strings.Contains(combined, "south_eastern_city"):
		return "city"
	case strings.Contains(combined, "archipelago"):
		return "archipelago"
	case strings.Contains(combined, "kamchatka"):
		return "kamchatka"
	case strings.Contains(combined, "northern_islands"):
		return "northern_islands"
	}
	id := strings.ToLower(strings.TrimSpace(level))
	id = strings.TrimPrefix(id, "levels/")
	id = strings.TrimSuffix(id, ".bin")
	id = strings.TrimSuffix(id, ".blk")
	if id == "" {
		return "unknown"
	}
	return id
}

// FormatMapLabel converts a canonical map ID into a human-readable display label.
func FormatMapLabel(mapID string) string {
	switch mapID {
	case "city":
		return "Southeastern City"
	case "archipelago":
		return "Archipelago"
	case "kamchatka":
		return "Kamchatka"
	case "northern_islands":
		return "Northern Islands"
	}
	clean := mapID
	for _, prefix := range []string{"air_", "avg_", "avn_"} {
		clean = strings.TrimPrefix(clean, prefix)
	}
	clean = strings.ReplaceAll(clean, "_", " ")
	words := strings.Fields(clean)
	for i, w := range words {
		r := []rune(w)
		if len(r) > 0 {
			r[0] = unicode.ToUpper(r[0])
			words[i] = string(r)
		}
	}
	if len(words) == 0 {
		return mapID
	}
	return strings.Join(words, " ")
}

func cstr(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		return string(b[:idx])
	}
	return string(b)
}

// Watcher polls War Thunder replay directories and invokes onNewReplay once a
// newly added or updated .wrpl file (> 500 KB) maintains an unchanged byte size
// across two consecutive scans >= 2 seconds apart.
type Watcher struct {
	ExtraDirs []string
	CacheDir  string

	mu       sync.Mutex
	seen     map[string]int64
	stableAt map[string]time.Time
	notified map[string]bool
	seeded   bool
}

// NewWatcher creates a replay directory watcher.
func NewWatcher(extraDirs []string, cacheDir string) *Watcher {
	return &Watcher{
		ExtraDirs: extraDirs,
		CacheDir:  cacheDir,
		seen:      make(map[string]int64),
		stableAt:  make(map[string]time.Time),
		notified:  make(map[string]bool),
	}
}

// Start runs the background polling loop until ctx is cancelled.
func (w *Watcher) Start(ctx context.Context, interval time.Duration, onNewReplay func(model.ReplayMeta)) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	w.seedBaseline()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			w.ScanOnce(now, onNewReplay)
		}
	}
}

func (w *Watcher) seedBaseline() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.seeded {
		return
	}
	w.seeded = true
	now := time.Now()
	for _, entry := range w.listCandidateFiles() {
		w.seen[entry.key] = entry.size
		w.stableAt[entry.key] = now
		w.notified[entry.key] = true
	}
}

// ScanOnce runs a single size-stability pass; exposed for deterministic testing.
func (w *Watcher) ScanOnce(now time.Time, onNewReplay func(model.ReplayMeta)) {
	files := w.listCandidateFiles()
	var ready []candidateFile

	w.mu.Lock()
	for _, entry := range files {
		if entry.size <= minReplaySize {
			continue
		}
		prevSize, exists := w.seen[entry.key]
		if !exists || prevSize != entry.size {
			w.seen[entry.key] = entry.size
			w.stableAt[entry.key] = now
			w.notified[entry.key] = false
			continue
		}
		if !w.notified[entry.key] && now.Sub(w.stableAt[entry.key]) >= 2*time.Second {
			w.notified[entry.key] = true
			ready = append(ready, entry)
		}
	}
	w.mu.Unlock()

	if onNewReplay == nil {
		return
	}
	for _, entry := range ready {
		meta, err := ExtractReplayMeta(entry.path, nil, w.CacheDir)
		if err != nil {
			continue
		}
		onNewReplay(meta)
	}
}

type candidateFile struct {
	key  string
	path string
	size int64
}

func (w *Watcher) listCandidateFiles() []candidateFile {
	dirs := FindReplayDirs()
	dirs = append(dirs, filterReadableDirs(w.ExtraDirs)...)
	dirs = filterReadableDirs(dirs)

	var out []candidateFile
	seenKeys := make(map[string]struct{})
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".wrpl") {
				return nil
			}
			key := path
			if runtime.GOOS == "windows" {
				key = strings.ToLower(path)
			}
			if _, ok := seenKeys[key]; ok {
				return nil
			}
			seenKeys[key] = struct{}{}
			info, statErr := d.Info()
			if statErr != nil {
				return nil
			}
			out = append(out, candidateFile{key: key, path: path, size: info.Size()})
			return nil
		})
	}
	return out
}
