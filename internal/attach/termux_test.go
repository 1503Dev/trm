package attach

import (
	"runtime"
	"testing"
)

func TestFullRedrawEnabled(t *testing.T) {
	clear := func() {
		for _, k := range []string{
			"TRM_FULL_REDRAW",
			"TERMUX_VERSION",
			"TERMUX_APP_PID",
			"TERMUX_MAIN_PACKAGE_FORMAT",
			"PREFIX",
			"ANDROID_ROOT",
			"ANDROID_DATA",
		} {
			t.Setenv(k, "")
		}
	}

	clear()
	t.Setenv("TRM_FULL_REDRAW", "1")
	if !fullRedrawEnabled() {
		t.Error("TRM_FULL_REDRAW=1 should force full redraw")
	}
	t.Setenv("TRM_FULL_REDRAW", "off")
	if fullRedrawEnabled() {
		t.Error("TRM_FULL_REDRAW=off should disable full redraw")
	}

	t.Setenv("TRM_FULL_REDRAW", "")
	if runtime.GOOS != "android" && fullRedrawEnabled() {
		t.Error("full redraw should be off outside Android/Termux")
	}
	if runtime.GOOS == "android" && !fullRedrawEnabled() {
		t.Error("full redraw should be on for Android")
	}

	t.Setenv("TERMUX_VERSION", "0.119.0")
	if !fullRedrawEnabled() {
		t.Error("TERMUX_VERSION should enable full redraw")
	}
	clear()
	t.Setenv("PREFIX", "/data/data/com.termux/files/usr")
	if !fullRedrawEnabled() {
		t.Error("Termux PREFIX should enable full redraw")
	}
	clear()
	t.Setenv("ANDROID_ROOT", "/system")
	t.Setenv("ANDROID_DATA", "/data")
	if !fullRedrawEnabled() {
		t.Error("Android environment should enable full redraw")
	}
}
