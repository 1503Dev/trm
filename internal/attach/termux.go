package attach

import (
	"os"
	"runtime"
	"strings"
)

// fullRedrawEnabled reports whether each frame should be painted from scratch
// instead of relying on the renderer's incremental diff. Termux can reflow or
// move rows when its soft keyboard changes the viewport height, and its
// terminal view may measure some glyphs differently from the renderer. Either
// can make the renderer's model drift from the real screen, leaving stale or
// missing cells. A complete repaint per frame keeps the model in sync.
//
// TRM_FULL_REDRAW=1 or 0 overrides the automatic detection.
func fullRedrawEnabled() bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("TRM_FULL_REDRAW"))); v != "" {
		switch v {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	if runtime.GOOS == "android" {
		return true
	}
	if os.Getenv("TERMUX_VERSION") != "" ||
		os.Getenv("TERMUX_APP_PID") != "" ||
		os.Getenv("TERMUX_MAIN_PACKAGE_FORMAT") != "" {
		return true
	}
	if strings.Contains(os.Getenv("PREFIX"), "com.termux") {
		return true
	}
	return os.Getenv("ANDROID_ROOT") != "" && os.Getenv("ANDROID_DATA") != ""
}
