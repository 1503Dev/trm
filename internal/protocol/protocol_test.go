package protocol

import "testing"

func TestValidName(t *testing.T) {
	valid := []string{"0", "demo", "dev-1", "名字", "a_b.c", "x:y"}
	for _, name := range valid {
		if !ValidName(name) {
			t.Errorf("ValidName(%q) = false, want true", name)
		}
	}
	invalid := []string{"", "-h", "bad name", "tab\tname", "line\nname", "trail ", " lead"}
	for _, name := range invalid {
		if ValidName(name) {
			t.Errorf("ValidName(%q) = true, want false", name)
		}
	}
}
