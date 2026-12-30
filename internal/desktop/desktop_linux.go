//go:build linux && !webkit

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// NativeEngine returns the active desktop engine label for /api/health and UI diagnostics.
func NativeEngine() string {
	return "linux-app-window"
}

// FocusExistingWindow is a no-op on generic Linux app-window builds.
func FocusExistingWindow(title string) bool {
	return false
}

// Run opens a dedicated chromeless desktop app window on Linux (Chromium/Chrome/Brave/Edge --app mode)
// when compiled without CGO WebKitGTK, falling back cleanly to xdg-open.
func Run(opts Options) error {
	dataDir := opts.DataDir
	if dataDir == "" {
		if base, err := os.UserCacheDir(); err == nil && base != "" {
			dataDir = filepath.Join(base, "wt-tac", "app-profile")
		}
	}
	if dataDir != "" {
		_ = os.MkdirAll(dataDir, 0o755)
	}

	browsers := []string{
		"chromium",
		"chromium-browser",
		"google-chrome",
		"google-chrome-stable",
		"brave-browser",
		"microsoft-edge",
		"vivaldi",
	}
	for _, b := range browsers {
		if bin, err := exec.LookPath(b); err == nil {
			args := []string{
				"--app=" + opts.URL,
				"--class=wt-tac",
				fmt.Sprintf("--window-size=%d,%d", maxInt(opts.Width, 1440), maxInt(opts.Height, 900)),
			}
			if dataDir != "" {
				args = append(args, "--user-data-dir="+dataDir)
			}
			cmd := exec.Command(bin, args...)
			if err := cmd.Start(); err == nil {
				if opts.OnReady != nil {
					opts.OnReady(func() {
						_ = cmd.Process.Kill()
					})
				}
				return cmd.Wait()
			}
		}
	}

	OpenExternalBrowser(opts.URL)
	return fmt.Errorf("no Chromium/WebKit desktop runtime found; opened in default browser")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
