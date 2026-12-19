//go:build windows

package i18n

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetUserDefaultLocaleName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")

// systemLocale returns the Windows user default locale. Environment variables
// such as LANG are honored first so that terminals with a POSIX environment
// (Git Bash, MSYS2) can override the Windows setting.
func systemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	buf := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
	r, _, _ := procGetUserDefaultLocaleName.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if r == 0 {
		return ""
	}
	n := int(r) - 1
	if n < 0 {
		n = 0
	}
	if n > len(buf) {
		n = len(buf)
	}
	return windows.UTF16ToString(buf[:n])
}
