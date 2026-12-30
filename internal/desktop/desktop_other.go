//go:build !windows && !linux

package desktop

func NativeEngine() string {
	return "browser"
}

func FocusExistingWindow(title string) bool {
	return false
}

func Run(opts Options) error {
	OpenExternalBrowser(opts.URL)
	return fmt.Errorf("native window not supported on this OS; opened in browser")
}
