//go:build darwin && cgo

package desktop

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

var onTerminate, onToggleLAN func()

// AppKit only works on the process's first thread. Locking during init is what
// guarantees that main() keeps running there.
func init() {
	runtime.LockOSThread()
}

//export wttacWillTerminate
func wttacWillTerminate() {
	if onTerminate != nil {
		onTerminate()
	}
}

//export wttacToggleLAN
func wttacToggleLAN() {
	if onToggleLAN != nil {
		onToggleLAN()
	}
}

// NativeEngine returns the active desktop engine label for /api/health and UI diagnostics.
func NativeEngine() string {
	return "macos-wkwebview"
}

// FocusExistingWindow brings an already-running WT-TAC window to the foreground.
func FocusExistingWindow(title string) bool {
	return C.wttac_focus_existing() != 0
}

// Run opens a native Cocoa window hosting WKWebView and blocks until it closes.
// It must be called from the main goroutine.
func Run(opts Options) error {
	title := opts.Title
	if title == "" {
		title = "WT-TAC"
	}
	w, h := opts.Width, opts.Height
	if w <= 0 {
		w = 1440
	}
	if h <= 0 {
		h = 900
	}
	debug := 0
	if opts.Debug {
		debug = 1
	}

	cTitle := C.CString(title)
	cURL := C.CString(opts.URL)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cURL))

	onTerminate, onToggleLAN = opts.OnTerminate, opts.OnToggleLAN
	lanMenu := -1
	if opts.OnToggleLAN != nil {
		lanMenu = 0
		if opts.LANEnabled {
			lanMenu = 1
		}
	}
	if opts.OnReady != nil {
		opts.OnReady(func() { C.wttac_close_window() })
	}
	if rc := C.wttac_run_window(cTitle, cURL, C.int(w), C.int(h), C.int(debug), C.int(lanMenu)); rc != 0 {
		OpenExternalBrowser(opts.URL)
		return fmt.Errorf("no macOS desktop session available; opened in default browser")
	}
	return nil
}
