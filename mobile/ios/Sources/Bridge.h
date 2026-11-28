// The Go backend (gui/mobile_ios.go), built as lib/libwismanga.a

/// Starts the server once and returns the URL to open; the caller frees it
char *WisStart(char *data, char *downloads);
void WisResume(void);
