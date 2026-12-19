//go:build !windows

package attach

// Let the outer terminal handle clipboard writes via OSC 52.
func writeClipboard(string) bool { return false }
func readClipboard() string      { return "" }
