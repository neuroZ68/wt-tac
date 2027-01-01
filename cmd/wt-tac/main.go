package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/wttac/wt-tac/internal/decoder"
	"github.com/wttac/wt-tac/internal/desktop"
	"github.com/wttac/wt-tac/internal/discovery"
	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/macapp"
	"github.com/wttac/wt-tac/internal/mcp"
	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/server"
	"github.com/wttac/wt-tac/internal/strategy"
	"github.com/wttac/wt-tac/internal/uistate"
	"github.com/wttac/wt-tac/internal/updater"
	"github.com/wttac/wt-tac/internal/version"
)

const defaultAssetsFallback = `E:\wt_analysis\assets\nt-map`

func main() {
	runtime.LockOSThread()

	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = strings.ToLower(args[0])
		args = args[1:]
	}
	attachParentConsoleIfCLI(cmd)

	fs := flag.NewFlagSet("wt-tac", flag.ExitOnError)
	port := fs.Int("port", 8787, "HTTP/WS/MCP server port")
	host := fs.String("host", defaultBindHost(runtime.GOOS), "Bind host ('0.0.0.0' for LAN/Mobile access, '127.0.0.1' for local-only)")
	localOnly := fs.Bool("local-only", false, "Bind only to 127.0.0.1 (disables LAN/Mobile access)")
	token := fs.String("token", os.Getenv("WT_TAC_TOKEN"), "Optional bearer token protecting MCP endpoints (/mcp, /sse, /messages)")
	webMode := fs.Bool("web", false, "Open WT-TAC in your default web browser instead of the native desktop window")
	noWindow := fs.Bool("no-window", false, "Run headless server without opening a desktop window or browser")
	noBrowser := fs.Bool("no-browser", false, "Alias for --no-window (headless server mode)")
	debugWebview := fs.Bool("debug-webview", false, "Enable WebView2 developer tools in native desktop mode")
	assetsFlag := fs.String("assets", "", "Path to assets/nt-map directory")
	cacheFlag := fs.String("cache", "", "Path to decoded replay cache directory")
	replayDir := fs.String("replay-dir", "", "Additional War Thunder Replays directory")
	liveLogDir := fs.String("live-log-dir", "", "Directory for rolling raw Port 8111 telemetry logs (default: <cache>/../live8111_logs)")
	liveLogMaxMB := fs.Int("live-log-max-mb", 0, "Override rolling Port 8111 log cap in MB (default: config.json or 750 MB)")
	focusPlayer := fs.String("player", "", "Override focus player nickname")
	wtDirFlag := fs.String("wt-dir", "", "Path to War Thunder installation directory")
	minBRFlag := fs.Float64("min-br", 9.7, "Minimum Battle Rating for aircraft extraction")
	jsonOut := fs.Bool("json", false, "Emit machine-readable JSON in CLI commands")
	args = reorderFlagsFirst(args)
	_ = fs.Parse(args)

	assetsDir := resolveAssetsDir(*assetsFlag)
	cacheDir := *cacheFlag
	if cacheDir == "" {
		cacheDir = mcp.DefaultCacheDir()
	}
	var extraDirs []string
	if *replayDir != "" {
		extraDirs = append(extraDirs, *replayDir)
	}

	bindHost := strings.TrimSpace(*host)
	if bindHost == "" {
		bindHost = "0.0.0.0"
	}
	if *localOnly {
		bindHost = "127.0.0.1"
	}
	authToken := strings.TrimSpace(*token)

	launchMode := "native"
	if *noWindow || *noBrowser {
		launchMode = "headless"
	} else if *webMode {
		launchMode = "web"
	}

	switch cmd {
	case "version":
		fmt.Printf("WT-TAC v%s (engine=%s, repo=%s)\n", version.CleanVersion(), desktop.NativeEngine(), version.GitHubRepo)
	case "update":
		runCLIUpdate(*jsonOut)
	case "scan":
		runScan(extraDirs, cacheDir, *jsonOut)
	case "analyze":
		target := "latest"
		if fs.NArg() > 0 {
			target = fs.Arg(0)
		}
		runAnalyze(target, *focusPlayer, extraDirs, cacheDir, *jsonOut)
	case "setup-mcp":
		runSetupMCP(bindHost, *port, authToken != "")
	case "sync-assets":
		runSyncAssets(*assetsFlag, assetsDir)
	case "sync-aircraft":
		runSyncAircraft(*wtDirFlag, assetsDir, *minBRFlag)
	case "mcp":
		runMCP(assetsDir, cacheDir, extraDirs, bindHost, *port, authToken, *liveLogDir, *liveLogMaxMB)
	case "serve":
		runServe(assetsDir, cacheDir, extraDirs, bindHost, *port, authToken, launchMode, *debugWebview, *liveLogDir, *liveLogMaxMB)
	default:
		fmt.Fprintf(os.Stderr, "Unknown subcommand %q. Available: serve, mcp, scan, analyze, setup-mcp, sync-assets, version, update\n", cmd)
		os.Exit(1)
	}
}

// defaultBindHost keeps macOS local-only: its firewall asks about every app that accepts
// network connections. The app menu or --host 0.0.0.0 opts in to LAN access there.
func defaultBindHost(goos string) string {
	if goos == "darwin" && !macapp.LANAllowed() {
		return "127.0.0.1"
	}
	return "0.0.0.0"
}

// lanRelaunchArgs keeps the original options but drops the bind address, which the menu switch now
// decides. The token is passed on even when it came from the environment, which `open` doesn't keep.
func lanRelaunchArgs(args []string, token string) []string {
	out := []string{}
	for i := 0; i < len(args); i++ {
		name, _, inline := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if strings.HasPrefix(args[i], "-") {
			switch name {
			case "host", "token":
				if !inline {
					i++
				}
				continue
			case "local-only":
				continue
			}
		}
		out = append(out, args[i])
	}
	if token != "" {
		out = append(out, "--token", token)
	}
	return out
}

// syncedAssets is where sync-assets keeps its copy of the maps in the macOS app's support folder.
var syncedAssets = filepath.Join("assets", "nt-map")

func resolveAssetsDir(explicit string) string {
	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	if env := os.Getenv("WT_TAC_ASSETS"); env != "" {
		candidates = append(candidates, env)
	}
	if dir := macapp.Synced(syncedAssets, version.CleanVersion()); dir != "" {
		candidates = append(candidates, dir)
	}
	if exe, err := os.Executable(); err == nil {
		if realExe, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = realExe
		}
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "assets", "nt-map"),
			filepath.Join(dir, "..", "assets", "nt-map"),
			filepath.Join(dir, "..", "share", "wt-tac", "assets", "nt-map"),
			filepath.Join(dir, "..", "Resources", "assets", "nt-map"), // macOS .app bundle
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "assets", "nt-map"),
			filepath.Join(wd, "..", "assets", "nt-map"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".local", "share", "wt-tac", "assets", "nt-map"))
	}
	candidates = append(candidates,
		"/usr/local/share/wt-tac/assets/nt-map",
		"/usr/share/wt-tac/assets/nt-map",
		defaultAssetsFallback,
	)

	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(c, "map_data_city.json")); err == nil && !st.IsDir() {
			abs, err := filepath.Abs(c)
			if err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

func buildStrategy(assetsDir string) *strategy.Engine {
	if assetsDir == "" {
		return nil
	}
	eng, err := strategy.NewEngine(assetsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[wt-tac] warning: strategy assets error (%s): %v\n", assetsDir, err)
		return nil
	}
	return eng
}

func runScan(extraDirs []string, cacheDir string, asJSON bool) {
	dirs := discovery.FindReplayDirs()
	for _, d := range extraDirs {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	replays, err := discovery.ScanReplays(extraDirs, cacheDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scan failed: %v\n", err)
		os.Exit(1)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"dirs": dirs, "replays": replays})
		return
	}
	fmt.Printf("Discovered %d replay directory(s):\n", len(dirs))
	for _, d := range dirs {
		fmt.Printf("  - %s\n", d)
	}
	fmt.Printf("\nFound %d replay(s) (showing latest 15):\n", len(replays))
	for i, r := range replays {
		if i >= 15 {
			break
		}
		fmt.Printf("  %2d. [%-18s] %-34s %5.1f MB  map=%-18s author=%s\n",
			i+1, r.GameType, r.FileName, r.FileSizeMB, r.MapLabel, r.Author)
	}
}

func runAnalyze(target, focusPlayer string, extraDirs []string, cacheDir string, asJSON bool) {
	ctx := mcp.NewAppContext(cacheDir, "", extraDirs, 8787, nil, nil, nil)
	m, err := ctx.LoadOrDecodeReplay(target, focusPlayer, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "analyze failed: %v\n", err)
		os.Exit(1)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(m); err != nil {
			fmt.Fprintf(os.Stderr, "json encode failed: %v\n", err)
			os.Exit(1)
		}
		return
	}
	fmt.Printf("=== %s (%s) ===\n", m.Meta.FileName, m.Header.GameType)
	fmt.Printf("Map: %s | Outcome: %s | Rank: #%d/%d (#%d/%d team) | Duration: %.1f min\n",
		m.Meta.MapLabel, m.Review.Outcome, m.Review.OverallRank, m.Review.TotalPlayers,
		m.Review.TeamRank, m.Review.TeamSize, m.Header.DurationS/60.0)
	fmt.Printf("Player: %s (T%d) | Score: %d (%.0f/min) | Air=%d Ground=%d (SAM=%d) Naval=%d | Deaths=%d Evades=%d\n",
		m.Review.PlayerName, m.Review.Team, m.Review.Score, m.Review.ScorePerMin,
		m.Review.AirKills, m.Review.GroundKills, m.Review.SAMKills, m.Review.NavalKills,
		m.Review.Deaths, m.Review.MissileEvades)
	if len(m.Review.CoachingNotes) > 0 {
		fmt.Println("\nCoaching Notes:")
		for _, n := range m.Review.CoachingNotes {
			fmt.Printf("  - %s\n", n)
		}
	}
	if m.Enemy.OpeningStrategy != "" {
		fmt.Printf("\nEnemy Strategy: %s\n", m.Enemy.OpeningStrategy)
	}
}

func buildMatcher(eng *strategy.Engine) live8111.MapMatcher {
	if eng == nil {
		return nil
	}
	var allBundles []*model.NEMapBundle
	for _, cfg := range eng.ListMaps() {
		for _, mir := range []bool{false, true} {
			if b, bErr := eng.GetMapBundle(cfg.ID, mir); bErr == nil && b != nil {
				allBundles = append(allBundles, b)
			}
		}
	}
	return live8111.NewNEBundleMatcher(allBundles)
}

func runCLIUpdate(asJSON bool) {
	mgr := updater.NewManager(version.GitHubRepo, version.CleanVersion(), nil, nil)
	mgr.CleanupStaleBackup()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := mgr.CheckNow(ctx)
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(st)
		if err != nil {
			os.Exit(1)
		}
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Update check failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Current: v%s | Latest: v%s | Mode: %s\n", st.CurrentVersion, st.LatestVersion, st.InstallMode)
	if !st.UpdateAvailable {
		fmt.Println("WT-TAC is up to date.")
		return
	}
	if !st.CanAutoInstall {
		fmt.Printf("Update available! Download from: %s\n", st.ReleaseURL)
		return
	}
	fmt.Printf("Downloading & verifying %s...\n", st.AssetName)
	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "Update failed: %v\n", err)
		os.Exit(1)
	}
	if st.InstallMode == "macos-app" {
		fmt.Println("Update installed. Quit WT-TAC if it is open, then open it again.")
		return
	}
	fmt.Println("Update installed — restarting WT-TAC.")
}

func resolveLiveLogDir(explicitLogDir, cacheDir string) string {
	if d := strings.TrimSpace(explicitLogDir); d != "" {
		return d
	}
	if env := strings.TrimSpace(os.Getenv("WT_TAC_LIVE_LOG_DIR")); env != "" {
		return env
	}
	if strings.TrimSpace(cacheDir) != "" {
		return filepath.Join(filepath.Dir(cacheDir), "live8111_logs")
	}
	return filepath.Join(filepath.Dir(mcp.DefaultCacheDir()), "live8111_logs")
}

func attachLiveLogStore(live *live8111.Poller, cacheDir, explicitLogDir string, overrideMaxMB int) {
	if live == nil {
		return
	}
	dir := resolveLiveLogDir(explicitLogDir, cacheDir)
	effOverride := overrideMaxMB
	if effOverride <= 0 {
		if _, err := os.Stat(filepath.Join(dir, "config.json")); os.IsNotExist(err) {
			if raw := strings.TrimSpace(os.Getenv("WT_TAC_LIVE_LOG_MAX_MB")); raw != "" {
				if n, err := strconv.Atoi(raw); err == nil && n >= live8111.MinLogMaxMB && n <= live8111.MaxLogMaxMB {
					effOverride = n
				}
			}
		}
	}
	ls, err := live8111.OpenLogStore(dir, effOverride)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[wt-tac] warning: failed to open 8111 log store (%s): %v\n", dir, err)
		return
	}
	live.AttachLogStore(ls)
	st := ls.Status()
	resumeNote := ""
	if st.HasCheckpoint {
		resumeNote = " (loaded active match checkpoint for mid-match resume)"
	}
	fmt.Fprintf(os.Stderr, "[wt-tac] Live 8111 logs: %s (cap=%d MB, used=%.1f MB, sessions=%d)%s\n",
		st.LogDir, st.MaxMB, st.UsedMB, st.SessionCount, resumeNote)
}

func runServe(assetsDir, cacheDir string, extraDirs []string, bindHost string, port int, authToken string, launchMode string, debugWebview bool, liveLogDir string, liveLogMaxMB int) {
	localURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	addr := net.JoinHostPort(bindHost, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err == nil && runtime.GOOS == "darwin" {
		// macOS lets 127.0.0.1:port and 0.0.0.0:port be bound at once, so a copy running with a
		// different --host doesn't make Listen fail. Nothing serves ln yet, so ask with it closed.
		_ = ln.Close()
		if conn, derr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 400*time.Millisecond); derr == nil {
			_ = conn.Close()
			err = fmt.Errorf("port %d is already in use", port)
		} else {
			ln, err = net.Listen("tcp", addr)
		}
	}
	if err != nil {
		client := &http.Client{Timeout: 400 * time.Millisecond}
		if resp, herr := client.Get(localURL + "/api/health"); herr == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				fmt.Fprintf(os.Stderr, "[wt-tac] Already running at %s\n", localURL)
				if launchMode == "web" {
					desktop.OpenExternalBrowser(localURL)
				} else if launchMode == "native" {
					if !desktop.FocusExistingWindow(version.WindowTitle) {
						if derr := desktop.Run(desktop.Options{
							Title:  version.WindowTitle,
							URL:    localURL + "/?desktop=native",
							Width:  1440,
							Height: 900,
							Debug:  debugWebview,
						}); derr != nil {
							fmt.Fprintf(os.Stderr, "[wt-tac] native window fallback: %v\n", derr)
						}
					}
				}
				return
			}
		}
		fmt.Fprintf(os.Stderr, "Failed to bind %s: %v\n", addr, err)
		os.Exit(1)
	}

	eng := buildStrategy(assetsDir)
	store := uistate.NewStore()
	live := live8111.NewPoller("")
	if cacheDir != "" {
		live.MapCacheDir = filepath.Join(cacheDir, "maps")
	}
	live.Matcher = buildMatcher(eng)
	attachLiveLogStore(live, cacheDir, liveLogDir, liveLogMaxMB)
	defer live.Close()
	appCtx := mcp.NewAppContext(cacheDir, assetsDir, extraDirs, port, eng, store, live)
	appCtx.BindHost = bindHost
	appCtx.AuthToken = authToken
	appCtx.DesktopMode = launchMode

	appCtx.OpenBrowserFn = func() {
		desktop.OpenExternalBrowser(localURL)
	}

	bgCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var closeWinFn func()
	updMgr := updater.NewManager(
		version.GitHubRepo,
		version.CleanVersion(),
		func(st updater.Status) {
			store.Broadcast("update_status", st)
		},
		func() {
			cancel()
			if closeWinFn != nil {
				closeWinFn()
			}
		},
	)
	updMgr.CleanupStaleBackup()
	appCtx.Updater = updMgr

	// Initial index + pre-warm newest 4 replays quietly
	if list, err := appCtx.ScanReplays(); err == nil && len(list) > 0 {
		go prewarmRecent(appCtx, list)
	}

	// Start Live 8111 Poller with automatic map/mirror/team switching
	liveSync := &autoSync{store: store}
	var lastResumedToastID string
	go live.Start(bgCtx, func(st model.LiveState) {
		if st.InMatch && st.ResumedSession && st.LogSessionID != "" && st.LogSessionID != lastResumedToastID {
			lastResumedToastID = st.LogSessionID
			msg := "Picked up mid-match 8111 session " + st.LogSessionID
			if st.DetectedMapName != "" {
				msg = st.DetectedMapName + " · " + msg
			}
			store.Broadcast("toast", map[string]any{
				"title":   "Live 8111 Resumed",
				"message": msg,
				"level":   "info",
			})
		}
		liveSync.observe(st, time.Now())
		st.MatchSeq = liveSync.matches
		store.Broadcast("live_update", st)
	})

	// Start Replay Auto-Watcher
	watcher := discovery.NewWatcher(extraDirs, cacheDir)
	go watcher.Start(bgCtx, 3*time.Second, func(meta model.ReplayMeta) {
		fmt.Fprintf(os.Stderr, "[wt-tac] New replay stabilized: %s (%s)\n", meta.FileName, meta.GameType)
		if m, err := decoder.DecodeAndCache(meta, cacheDir, "", false); err == nil {
			meta.Decoded = true
			if meta.FileSizeMB >= 1.5 && m.AIAnalysis == nil {
				appCtx.QueueReplayForAI(meta, "new_replay", "")
				meta.AIStatus = "pending"
			}
			store.Broadcast("replay_indexed", meta)
			_, _ = appCtx.ScanReplays()
			if hookCmd := strings.TrimSpace(os.Getenv("WT_TAC_AI_CMD")); hookCmd != "" && meta.FileSizeMB >= 1.5 {
				go func(rm model.ReplayMeta) {
					ctxHook, cancelHook := context.WithTimeout(bgCtx, 5*time.Minute)
					defer cancelHook()
					var cmd *exec.Cmd
					if runtime.GOOS == "windows" {
						cmd = exec.CommandContext(ctxHook, "cmd", "/C", hookCmd)
					} else {
						cmd = exec.CommandContext(ctxHook, "sh", "-c", hookCmd)
					}
					hideCmdWindow(cmd)
					cmd.Env = append(os.Environ(),
						"WT_TAC_REPLAY_ID="+rm.ID,
						"WT_TAC_REPLAY_MAP="+rm.MapLabel,
						fmt.Sprintf("WT_TAC_SERVER_URL=http://127.0.0.1:%d", port),
					)
					cmd.Stderr = os.Stderr
					if hookErr := cmd.Run(); hookErr != nil {
						fmt.Fprintf(os.Stderr, "[wt-tac] WT_TAC_AI_CMD failed for %s: %v\n", rm.ID, hookErr)
					}
				}(meta)
			}
		}
	})

	mcpSrv := mcp.NewServer(appCtx)
	handler := server.NewHandler(appCtx, mcpSrv)
	httpSrv := &http.Server{Addr: addr, Handler: handler}

	netInfo := server.DiscoverLAN(bindHost, port, authToken != "")
	fmt.Fprintf(os.Stderr, "[wt-tac] v%s (%s, mode=%s) live at %s\n", version.CleanVersion(), desktop.NativeEngine(), launchMode, localURL)
	fmt.Fprintf(os.Stderr, "[wt-tac] Streamable HTTP MCP endpoint at %s/mcp (Legacy SSE at %s/sse)\n", localURL, localURL)
	if netInfo.LanEnabled && netInfo.PrimaryIP != "" {
		fmt.Fprintf(os.Stderr, "[wt-tac] Mobile / LAN Web UI at %s (firewall=%s)\n", netInfo.PrimaryURL, netInfo.FirewallStatus)
		fmt.Fprintf(os.Stderr, "[wt-tac] Mobile / LAN MCP at %s (SSE: %s)\n", netInfo.PrimaryMcpURL, netInfo.PrimarySseURL)
	}
	if authToken != "" {
		fmt.Fprintf(os.Stderr, "[wt-tac] MCP Bearer token protection ENABLED\n")
	}
	if assetsDir != "" {
		fmt.Fprintf(os.Stderr, "[wt-tac] 4K NE Assets loaded from %s\n", assetsDir)
	}

	// Non-blocking background update check 5s after launch
	go func() {
		select {
		case <-bgCtx.Done():
			return
		case <-time.After(5 * time.Second):
			checkCtx, cancelChk := context.WithTimeout(bgCtx, 20*time.Second)
			defer cancelChk()
			_, _ = updMgr.CheckNow(checkCtx)
		}
	}()

	go func() {
		<-bgCtx.Done()
		shCtx, cancelSh := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelSh()
		_ = httpSrv.Shutdown(shCtx)
	}()

	if launchMode == "native" {
		serveErr := make(chan error, 1)
		go func() {
			if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
				serveErr <- err
			}
			close(serveErr)
		}()

		windowClosed := make(chan struct{})
		lanOn := bindHost != "127.0.0.1" && bindHost != "localhost" && bindHost != "::1"
		var toggleLAN func()
		if app := macapp.BundlePath(); app != "" {
			toggleLAN = func() {
				if err := macapp.SetLANAllowed(!lanOn); err != nil && !os.IsNotExist(err) {
					fmt.Fprintf(os.Stderr, "[wt-tac] could not save phone/iPad access: %v\n", err)
					return
				}
				if err := macapp.RelaunchAfterExit(app, lanRelaunchArgs(os.Args[1:], authToken)...); err != nil {
					fmt.Fprintf(os.Stderr, "[wt-tac] restart failed: %v\n", err)
					return
				}
				cancel() // closes the window and exits
			}
		}
		err := desktop.Run(desktop.Options{
			Title:  version.WindowTitle,
			URL:    localURL + "/?desktop=native",
			Width:  1440,
			Height: 900,
			Debug:  debugWebview,
			OnReady: func(closeFn func()) {
				closeWinFn = closeFn
				// Ctrl+C or SIGTERM stops the server, so take the window down with it.
				go func() {
					select {
					case <-windowClosed:
					case <-bgCtx.Done():
						closeFn()
					}
				}()
			},
			OnTerminate: func() {
				cancel()
				live.Close()
			},
			OnToggleLAN: toggleLAN,
			LANEnabled:  lanOn,
		})
		close(windowClosed)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[wt-tac] native window fallback: %v\n", err)
			// Keep server alive if we fell back to the external browser
			if sErr := <-serveErr; sErr != nil {
				fmt.Fprintf(os.Stderr, "HTTP server error: %v\n", sErr)
				os.Exit(1)
			}
			return
		}
		cancel()
		shCtx, cancelSh := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelSh()
		_ = httpSrv.Shutdown(shCtx)
		return
	}

	if launchMode == "web" {
		go func() {
			time.Sleep(300 * time.Millisecond)
			desktop.OpenExternalBrowser(localURL)
		}()
	}

	if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "HTTP server error: %v\n", err)
		os.Exit(1)
	}
}

func runMCP(assetsDir, cacheDir string, extraDirs []string, bindHost string, port int, authToken string, liveLogDir string, liveLogMaxMB int) {
	eng := buildStrategy(assetsDir)
	store := uistate.NewStore()
	live := live8111.NewPoller("")
	if cacheDir != "" {
		live.MapCacheDir = filepath.Join(cacheDir, "maps")
	}
	live.Matcher = buildMatcher(eng)
	appCtx := mcp.NewAppContext(cacheDir, assetsDir, extraDirs, port, eng, store, live)
	appCtx.BindHost = bindHost
	appCtx.AuthToken = authToken

	// Probe whether a live wt-tac HTTP UI server is already running on port
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/api/health", port)
	client := &http.Client{Timeout: 300 * time.Millisecond}
	if resp, err := client.Get(healthURL); err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			appCtx.BridgeURL = fmt.Sprintf("http://127.0.0.1:%d", port)
			fmt.Fprintf(os.Stderr, "[wt-tac mcp] Bridging live UI state to running server at %s\n", appCtx.BridgeURL)
		}
	}

	bgCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// If no server was already running, start embedded HTTP/WS server in background so browser can connect anytime
	if appCtx.BridgeURL == "" {
		addr := net.JoinHostPort(bindHost, strconv.Itoa(port))
		if ln, err := net.Listen("tcp", addr); err == nil {
			attachLiveLogStore(live, cacheDir, liveLogDir, liveLogMaxMB)
			defer live.Close()
			mcpSrv := mcp.NewServer(appCtx)
			handler := server.NewHandler(appCtx, mcpSrv)
			go live.Start(bgCtx, func(st model.LiveState) {
				store.Broadcast("live_update", st)
			})
			watcher := discovery.NewWatcher(extraDirs, cacheDir)
			go watcher.Start(bgCtx, 4*time.Second, func(meta model.ReplayMeta) {
				if _, derr := decoder.DecodeAndCache(meta, cacheDir, "", false); derr == nil {
					meta.Decoded = true
					store.Broadcast("replay_indexed", meta)
					_, _ = appCtx.ScanReplays()
				}
			})
			httpSrv := &http.Server{Handler: handler}
			go func() {
				_ = httpSrv.Serve(ln)
			}()
			fmt.Fprintf(os.Stderr, "[wt-tac mcp] Started embedded HTTP/WS tactical UI at http://127.0.0.1:%d (bound %s)\n", port, addr)
		}
	}

	mcpSrv := mcp.NewServer(appCtx)
	if err := mcpSrv.ServeSTDIO(); err != nil {
		fmt.Fprintf(os.Stderr, "[wt-tac mcp] stdio error: %v\n", err)
		os.Exit(1)
	}
}

func prewarmRecent(appCtx *mcp.AppContext, list []model.ReplayMeta) {
	warmed := 0
	for _, meta := range list {
		if meta.FileSizeMB < 1.5 {
			continue
		}
		if _, err := appCtx.LoadOrDecodeReplay(meta.ID, "", false); err == nil {
			warmed++
		}
		if warmed >= 4 {
			break
		}
	}
}

func runSetupMCP(bindHost string, port int, tokenRequired bool) {
	exe, err := os.Executable()
	if err != nil {
		if runtime.GOOS == "windows" {
			exe = `.\dist\wt-tac.exe`
		} else {
			exe = `./dist/wt-tac-linux-amd64`
		}
	}
	netInfo := server.DiscoverLAN(bindHost, port, tokenRequired)
	httpURL := fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
	fmt.Println("=== WT-TAC MCP Configuration Snippets ===")
	fmt.Printf("Executable: %s\n", exe)
	fmt.Printf("Local Streamable HTTP URL: %s\n", httpURL)
	if netInfo.LanEnabled && netInfo.PrimaryIP != "" {
		fmt.Printf("Mobile / LAN Web UI:       %s\n", netInfo.PrimaryURL)
		fmt.Printf("Mobile / LAN MCP (HTTP):   %s\n", netInfo.PrimaryMcpURL)
		fmt.Printf("Mobile / LAN MCP (SSE):    %s\n", netInfo.PrimarySseURL)
		fmt.Printf("Firewall tip (Admin):      %s\n", netInfo.FirewallCommand)
	}
	fmt.Println()

	fmt.Println("1) Antigravity (~/.gemini/antigravity/mcp_config.json):")
	ag, _ := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			"wt-tac": map[string]any{
				"serverUrl": httpURL,
			},
			"wt-tac-stdio": map[string]any{
				"command": exe,
				"args":    []string{"mcp"},
			},
		},
	}, "", "  ")
	fmt.Println(string(ag))

	fmt.Println("\n2) Claude Code (CLI or .mcp.json):")
	fmt.Printf("claude mcp add --transport http wt-tac %s\n", httpURL)
	fmt.Printf("# or STDIO:\nclaude mcp add wt-tac -- \"%s\" mcp\n", exe)

	fmt.Println("\n3) OpenAI Codex (~/.codex/config.toml):")
	fmt.Printf("[mcp_servers.wt_tac]\nurl = \"%s\"\n", httpURL)
	fmt.Printf("\n# or STDIO:\n[mcp_servers.wt_tac]\ncommand = %q\nargs = [\"mcp\"]\n", exe)
}

func runSyncAssets(explicitDir, resolvedDir string) {
	targetDir := explicitDir
	if targetDir == "" {
		targetDir = resolvedDir
	}
	if targetDir == "" {
		if exe, err := os.Executable(); err == nil {
			targetDir = filepath.Join(filepath.Dir(exe), "assets", "nt-map")
		} else {
			targetDir = filepath.Join(".", "assets", "nt-map")
		}
	}
	if dir := macapp.SupportDir(); dir != "" && explicitDir == "" {
		// Changing files inside the .app breaks its signature.
		targetDir = filepath.Join(dir, syncedAssets)
	}
	absTarget, err := filepath.Abs(targetDir)
	if err == nil {
		targetDir = absTarget
	}

	const repoURL = "https://github.com/majorlier/nuclear-thunder-interactive-map.git"
	if _, err := exec.LookPath("git"); err != nil {
		fmt.Fprintf(os.Stderr, "git is not installed on PATH. Please clone %s manually into %s (excluding *.dds).\n", repoURL, targetDir)
		os.Exit(1)
	}

	// If target itself is a git clone, fast-forward pull directly
	if _, err := os.Stat(filepath.Join(targetDir, ".git")); err == nil {
		fmt.Printf("Updating existing git repository in %s...\n", targetDir)
		c := exec.Command("git", "-C", targetDir, "pull", "--ff-only")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "git pull failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Assets updated.")
		return
	}

	tmpDir, err := os.MkdirTemp("", "wt-tac-nt-sync-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create temp dir: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	fmt.Printf("Cloning latest 4K Nuclear Escalation assets from %s...\n", repoURL)
	clone := exec.Command("git", "clone", "--depth", "1", repoURL, tmpDir)
	clone.Stdout = os.Stdout
	clone.Stderr = os.Stderr
	if err := clone.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "git clone failed: %v\n", err)
		os.Exit(1)
	}

	if macapp.SupportDir() != "" && explicitDir == "" && resolvedDir != "" && resolvedDir != targetDir {
		// Start from the bundled maps, which also hold files that upstream doesn't have.
		err := os.RemoveAll(targetDir)
		if err == nil {
			err = os.CopyFS(targetDir, os.DirFS(resolvedDir))
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to prepare %s: %v\n", targetDir, err)
			os.Exit(1)
		}
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create %s: %v\n", targetDir, err)
		os.Exit(1)
	}

	copied := 0
	walkErr := filepath.WalkDir(tmpDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(tmpDir, path)
		if err != nil || rel == "." {
			return nil
		}
		lowName := strings.ToLower(d.Name())
		if d.IsDir() {
			if lowName == ".git" || lowName == ".github" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(targetDir, rel), 0o755)
		}
		if strings.HasSuffix(lowName, ".dds") {
			return nil
		}
		dst := filepath.Join(targetDir, rel)
		if err := copyAssetFile(path, dst); err != nil {
			return err
		}
		copied++
		return nil
	})
	if walkErr != nil {
		fmt.Fprintf(os.Stderr, "asset sync copy failed: %v\n", walkErr)
		os.Exit(1)
	}
	if explicitDir == "" {
		if err := macapp.MarkSynced(syncedAssets, version.CleanVersion()); err != nil {
			fmt.Fprintf(os.Stderr, "failed to finish the asset sync: %v\n", err)
			os.Exit(1)
		}
	}
	fmt.Printf("Synced %d asset files (excluding .dds/.git) into %s\n", copied, targetDir)
}

func runSyncAircraft(explicitWTDir, assetsDir string, minBR float64) {
	wtDir := strings.TrimSpace(explicitWTDir)
	if wtDir == "" {
		dirs := discovery.FindWarThunderInstallDirs()
		if len(dirs) > 0 {
			wtDir = dirs[0]
		}
	}
	if wtDir == "" {
		fmt.Fprintf(os.Stderr, "No War Thunder installation directory found. Pass --wt-dir <path>.\n")
		os.Exit(1)
	}
	fmt.Printf("Extracting BR >= %.1f aircraft catalog from %s...\n", minBR, wtDir)
	catalog, err := strategy.ExtractAircraftCatalogFromWT(wtDir, minBR)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Extraction failed: %v\n", err)
		os.Exit(1)
	}
	b, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Marshal failed: %v\n", err)
		os.Exit(1)
	}
	outPaths := []string{
		filepath.Join("internal", "strategy", "aircraft_catalog.json"),
		filepath.Join("assets", "aircraft_catalog.json"),
	}
	if assetsDir != "" {
		outPaths = append(outPaths, filepath.Join(filepath.Dir(assetsDir), "aircraft_catalog.json"))
	}
	if dir := macapp.SupportDir(); dir != "" {
		outPaths = []string{filepath.Join(dir, "aircraft_catalog.json")}
	}
	seen := map[string]bool{}
	for _, p := range outPaths {
		abs, _ := filepath.Abs(p)
		key := strings.ToLower(abs)
		if seen[key] {
			continue
		}
		seen[key] = true
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err == nil {
			if err := os.WriteFile(abs, b, 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to write %s: %v\n", abs, err)
			} else {
				if merr := macapp.MarkSynced("aircraft_catalog.json", version.CleanVersion()); merr != nil {
					fmt.Fprintf(os.Stderr, "Failed to finish the aircraft sync: %v\n", merr)
				}
				fmt.Printf("Wrote %d aircraft (%d KB) -> %s\n", len(catalog), len(b)/1024, abs)
			}
		}
	}
}

func copyAssetFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// reorderFlagsFirst allows Go's flag.FlagSet to parse flags even when placed after positional args (e.g. `analyze latest_arb --json`).
func reorderFlagsFirst(args []string) []string {
	var flagsPart, posPart []string
	valueFlags := map[string]bool{
		"-port": true, "--port": true,
		"-host": true, "--host": true,
		"-token": true, "--token": true,
		"-assets": true, "--assets": true,
		"-cache": true, "--cache": true,
		"-replay-dir": true, "--replay-dir": true,
		"-live-log-dir": true, "--live-log-dir": true,
		"-live-log-max-mb": true, "--live-log-max-mb": true,
		"-player": true, "--player": true,
		"-wt-dir": true, "--wt-dir": true,
		"-min-br": true, "--min-br": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flagsPart = append(flagsPart, a)
			if valueFlags[a] && i+1 < len(args) {
				i++
				flagsPart = append(flagsPart, args[i])
			}
		} else {
			posPart = append(posPart, a)
		}
	}
	return append(flagsPart, posPart...)
}
