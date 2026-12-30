//go:build windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	procFindWindowW        = user32.NewProc("FindWindowW")
	procShowWindow         = user32.NewProc("ShowWindow")
	procIsIconic           = user32.NewProc("IsIconic")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procSetForegroundWin   = user32.NewProc("SetForegroundWindow")
	dwmapi                 = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttrib = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	swShow                           = 5
	swRestore                        = 9
	smCxScreen                       = 0
	smCyScreen                       = 1
	dwmwaUseImmersiveDarkMode        = 20
	dwmwaUseImmersiveDarkModePre20H1 = 19
	dwmwaCaptionColor                = 35
)

// NativeEngine returns the active desktop engine label for /api/health and UI diagnostics.
func NativeEngine() string {
	return "windows-webview2"
}

// FocusExistingWindow brings an already-running WT-TAC native window to the foreground.
// Returns true if an existing window with matching title was found.
func FocusExistingWindow(title string) bool {
	if title == "" {
		return false
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(titlePtr)))
	if hwnd == 0 {
		return false
	}
	if isIconic, _, _ := procIsIconic.Call(hwnd); isIconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swShow)
	}
	procSetForegroundWin.Call(hwnd)
	return true
}

// Run opens the native Windows Edge WebView2 software window (pure Go, zero CGO).
// If WebView2 Runtime is unavailable, falls back to Edge/Chrome --app mode or default browser.
func Run(opts Options) error {
	title := opts.Title
	if title == "" {
		title = "WT-TAC"
	}
	w := opts.Width
	if w <= 0 {
		w = 1440
	}
	h := opts.Height
	if h <= 0 {
		h = 900
	}
	if screenW, _, _ := procGetSystemMetrics.Call(smCxScreen); screenW > 200 && w > int(screenW)-80 {
		w = int(screenW) - 80
	}
	if screenH, _, _ := procGetSystemMetrics.Call(smCyScreen); screenH > 200 && h > int(screenH)-80 {
		h = int(screenH) - 80
	}

	dataDir := opts.DataDir
	if dataDir == "" {
		if base, err := os.UserCacheDir(); err == nil && base != "" {
			dataDir = filepath.Join(base, "wt-tac", "webview2")
		}
	}
	if dataDir != "" {
		_ = os.MkdirAll(dataDir, 0o755)
	}

	wv := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     opts.Debug,
		AutoFocus: true,
		DataPath:  dataDir,
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  uint(w),
			Height: uint(h),
			IconId: 1, // Embedded radar icon from cmd/wt-tac/rsrc_windows_amd64.syso
			Center: true,
		},
	})
	if wv == nil {
		return launchChromelessFallback(opts.URL, dataDir)
	}
	defer wv.Destroy()

	if hwnd := wv.Window(); hwnd != nil {
		applyWindowsDarkFrame(uintptr(hwnd))
	}

	if opts.OnReady != nil {
		opts.OnReady(func() {
			wv.Dispatch(func() {
				wv.Terminate()
			})
		})
	}

	wv.Navigate(opts.URL)
	wv.Run()
	return nil
}

func applyWindowsDarkFrame(hwnd uintptr) {
	if procDwmSetWindowAttrib.Find() != nil {
		return
	}
	dark := int32(1)
	procDwmSetWindowAttrib.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	procDwmSetWindowAttrib.Call(hwnd, dwmwaUseImmersiveDarkModePre20H1, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	// Match Tacview dark header (#08101c -> BGR 0x001c1008) on Windows 11
	captionBGR := uint32(0x001c1008)
	procDwmSetWindowAttrib.Call(hwnd, dwmwaCaptionColor, uintptr(unsafe.Pointer(&captionBGR)), unsafe.Sizeof(captionBGR))
}

func launchChromelessFallback(url, dataDir string) error {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, bin := range candidates {
		if bin == "" {
			continue
		}
		if st, err := os.Stat(bin); err == nil && !st.IsDir() {
			args := []string{
				"--app=" + url,
				"--window-size=1440,900",
			}
			if dataDir != "" {
				args = append(args, "--user-data-dir="+filepath.Join(dataDir, "edge-app"))
			}
			cmd := exec.Command(bin, args...)
			if err := cmd.Start(); err == nil {
				return cmd.Wait()
			}
		}
	}
	OpenExternalBrowser(url)
	return fmt.Errorf("WebView2 runtime unavailable; opened in default browser")
}
