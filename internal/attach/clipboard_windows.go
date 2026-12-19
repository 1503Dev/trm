package attach

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	setClipboardData = user32.NewProc("SetClipboardData")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalFree       = kernel32.NewProc("GlobalFree")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	moveMemory       = kernel32.NewProc("RtlMoveMemory")
	globalSize       = kernel32.NewProc("GlobalSize")
)

const unicodeText = 13 // CF_UNICODETEXT

func readClipboard() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := openClipboard.Call(0); ok == 0 {
		return ""
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboardData.Call(unicodeText)
	if h == 0 {
		return ""
	}
	size, _, _ := globalSize.Call(h)
	if size < 2 || size > 16<<20 {
		return ""
	}
	ptr, _, _ := globalLock.Call(h)
	if ptr == 0 {
		return ""
	}
	defer globalUnlock.Call(h)
	data := make([]uint16, size/2)
	moveMemory.Call(uintptr(unsafe.Pointer(&data[0])), ptr, uintptr(len(data))*2)
	text := windows.UTF16ToString(data)
	return strings.ReplaceAll(text, "\r\n", "\n")
}

func writeClipboard(text string) bool {
	data, err := windows.UTF16FromString(strings.ReplaceAll(text, "\n", "\r\n"))
	if err != nil {
		return false
	}
	h, _, _ := globalAlloc.Call(2, uintptr(len(data))*2) // GMEM_MOVEABLE
	if h == 0 {
		return false
	}
	defer func() {
		if h != 0 {
			globalFree.Call(h)
		}
	}()
	ptr, _, _ := globalLock.Call(h)
	if ptr == 0 {
		return false
	}
	moveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data))*2)
	globalUnlock.Call(h)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := openClipboard.Call(0); ok == 0 {
		return false
	}
	defer closeClipboard.Call()
	if ok, _, _ := emptyClipboard.Call(); ok == 0 {
		return false
	}
	if ok, _, _ := setClipboardData.Call(unicodeText, h); ok == 0 {
		return false
	}
	h = 0 // ownership transferred to the clipboard
	return true
}
