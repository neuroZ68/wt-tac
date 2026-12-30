//go:build linux && webkit

package desktop

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>

static void wttac_on_destroy(GtkWidget *w, gpointer data) {
    (void)w;
    (void)data;
    gtk_main_quit();
}

static gboolean wttac_quit_idle(gpointer data) {
    (void)data;
    gtk_main_quit();
    return G_SOURCE_REMOVE;
}

static void wttac_request_quit() {
    g_idle_add(wttac_quit_idle, NULL);
}

static int wttac_run_webkit(const char *title, const char *url, int width, int height, const char *icon_path) {
    if (!gtk_init_check(0, NULL)) {
        return 1;
    }
    GtkSettings *gsettings = gtk_settings_get_default();
    if (gsettings != NULL) {
        g_object_set(gsettings, "gtk-application-prefer-dark-theme", TRUE, NULL);
    }

    GtkWidget *window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), title);
    gtk_window_set_default_size(GTK_WINDOW(window), width, height);
    gtk_window_set_position(GTK_WINDOW(window), GTK_WIN_POS_CENTER);
    gtk_window_set_wmclass(GTK_WINDOW(window), "wt-tac", "WT-TAC");
    if (icon_path != NULL && icon_path[0] != '\0') {
        gtk_window_set_icon_from_file(GTK_WINDOW(window), icon_path, NULL);
    } else {
        gtk_window_set_icon_name(GTK_WINDOW(window), "wt-tac");
    }

    WebKitSettings *settings = webkit_settings_new();
    webkit_settings_set_enable_javascript(settings, TRUE);
    webkit_settings_set_enable_webgl(settings, TRUE);
    webkit_settings_set_enable_accelerated_2d_canvas(settings, TRUE);
    webkit_settings_set_enable_webaudio(settings, TRUE);
    webkit_settings_set_hardware_acceleration_policy(settings, WEBKIT_HARDWARE_ACCELERATION_POLICY_ALWAYS);

    GtkWidget *webview = webkit_web_view_new_with_settings(settings);
    GdkRGBA bg = { 0.016, 0.031, 0.063, 1.0 }; // #040810
    webkit_web_view_set_background_color(WEBKIT_WEB_VIEW(webview), &bg);

    gtk_container_add(GTK_CONTAINER(window), webview);
    g_signal_connect(window, "destroy", G_CALLBACK(wttac_on_destroy), NULL);

    webkit_web_view_load_uri(WEBKIT_WEB_VIEW(webview), url);
    gtk_widget_show_all(window);
    gtk_main();
    return 0;
}
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"
)

// NativeEngine returns the active desktop engine label for /api/health and UI diagnostics.
func NativeEngine() string {
	return "linux-webkit2gtk"
}

// FocusExistingWindow is not needed on single-process GTK launch.
func FocusExistingWindow(title string) bool {
	return false
}

// Run opens a true native GTK3 + WebKit2GTK desktop application window on Linux.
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

	iconPath := findLinuxIcon()

	cTitle := C.CString(title)
	cURL := C.CString(opts.URL)
	cIcon := C.CString(iconPath)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cURL))
	defer C.free(unsafe.Pointer(cIcon))

	if opts.OnReady != nil {
		opts.OnReady(func() {
			C.wttac_request_quit()
		})
	}

	rc := C.wttac_run_webkit(cTitle, cURL, C.int(w), C.int(h), cIcon)
	if rc != 0 {
		OpenExternalBrowser(opts.URL)
		return fmt.Errorf("GTK display unavailable (rc=%d); opened browser fallback", int(rc))
	}
	return nil
}

func findLinuxIcon() string {
	candidates := []string{
		"/usr/share/icons/hicolor/256x256/apps/wt-tac.png",
		"/usr/share/icons/hicolor/scalable/apps/wt-tac.svg",
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append([]string{
			filepath.Join(dir, "..", "share", "icons", "hicolor", "256x256", "apps", "wt-tac.png"),
			filepath.Join(dir, "wt-tac-256.png"),
		}, candidates...)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
