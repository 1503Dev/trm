//go:build !windows

package i18n

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// systemLocale returns the locale the operating system is configured to use.
// POSIX variables take precedence in the usual order. On Android (Termux) the
// locale is read from system properties when the environment does not set one.
func systemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	if runtime.GOOS == "android" {
		for _, prop := range []string{"persist.sys.locale", "ro.product.locale"} {
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			out, err := exec.CommandContext(ctx, "/system/bin/getprop", prop).Output()
			cancel()
			if err == nil {
				if v := strings.TrimSpace(string(out)); v != "" {
					return v
				}
			}
		}
	}
	return ""
}
