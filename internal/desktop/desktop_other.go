//go:build !windows && !linux && !(darwin && cgo)

package desktop

import "fmt"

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
