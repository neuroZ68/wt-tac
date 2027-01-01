int wttac_run_window(const char *title, const char *url, int width, int height, int debug, int lan_menu);
void wttac_close_window(void);
int wttac_focus_existing(void);

// Implemented in Go (desktop_darwin.go).
extern void wttacWillTerminate(void);
extern void wttacToggleLAN(void);
