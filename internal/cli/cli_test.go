package cli

import "testing"

func TestVersionLine(t *testing.T) {
	if Version != "1.0.0" {
		t.Fatalf("Version = %q, want 1.0.0", Version)
	}
	if got := versionLine(); got != "v1.0.0" {
		t.Fatalf("versionLine() = %q, want v1.0.0", got)
	}
}
