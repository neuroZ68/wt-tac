package desktop

import (
	"os/exec"
	"runtime"
)

// Options configures the native desktop application window.
type Options struct {
	Title   string
	URL     string
	Width   int
	Height  int
	DataDir string
	Debug   bool
	OnReady func(closeWindow func())
	// OnTerminate runs when the OS ends the process without Run returning (macOS Quit and logout).
	OnTerminate func()
	// OnToggleLAN, if set, adds a macOS menu switch for phone/iPad access, checked when LANEnabled.
	OnToggleLAN func()
	LANEnabled  bool
}

// OpenExternalBrowser opens url in the user's default system web browser.
func OpenExternalBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		for _, opener := range []string{"xdg-open", "wslview", "sensible-browser"} {
			if path, err := exec.LookPath(opener); err == nil {
				if err := exec.Command(path, url).Start(); err == nil {
					return
				}
			}
		}
	}
}
