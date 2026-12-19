package daemon

import (
	"io"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"charm.land/cvt"

	"1503dev/trm/internal/protocol"
)

func TestSessionMouseModeTracking(t *testing.T) {
	s := &Session{name: "a", emu: cvt.NewSafeEmulator(20, 5)}
	s.watchMouseModes()

	steps := []struct {
		seq  string
		want protocol.MouseMode
	}{
		{"\x1b[?1000h", protocol.MouseModeClick},
		{"\x1b[?1006h", protocol.MouseModeClick},
		{"\x1b[?1002h", protocol.MouseModeDrag},
		{"\x1b[?1003h", protocol.MouseModeMotion},
		{"\x1b[?1003l", protocol.MouseModeDrag},
		{"\x1b[?1002l", protocol.MouseModeClick},
		{"\x1b[?1001h", protocol.MouseModeClick},
		{"\x1b[?1000l\x1b[?1001l", protocol.MouseModeNone},
		{"\x1b[?9h", protocol.MouseModePress},
	}
	for _, step := range steps {
		if _, err := s.emu.Write([]byte(step.seq)); err != nil {
			t.Fatalf("write %q: %v", step.seq, err)
		}
		if got := s.MouseMode(); got != step.want {
			t.Fatalf("MouseMode after %q = %v, want %v", step.seq, got, step.want)
		}
		if got := s.Snapshot().MouseMode; got != step.want {
			t.Fatalf("Snapshot.MouseMode after %q = %v, want %v", step.seq, got, step.want)
		}
	}

	// RIS resets all modes and must clear the tracked mouse modes.
	if _, err := s.emu.Write([]byte("\x1bc")); err != nil {
		t.Fatalf("RIS: %v", err)
	}
	if got := s.MouseMode(); got != protocol.MouseModeNone {
		t.Fatalf("MouseMode after RIS = %v, want none", got)
	}
}

func TestRightClickEncoding(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"\x1b[?1000h", "\x1b[M\x22!\x22\x1b[M#!\x22"},
		{"\x1b[?1000h\x1b[?1006h", "\x1b[<2;1;2M\x1b[<2;1;2m"},
	} {
		s := &Session{emu: cvt.NewSafeEmulator(20, 5)}
		s.watchMouseModes()
		defer s.emu.Close()
		if _, err := s.emu.Write([]byte(tc.mode)); err != nil {
			t.Fatal(err)
		}
		data := make(chan string, 1)
		go func() {
			buf := make([]byte, len(tc.want))
			n, _ := io.ReadFull(s.emu, buf)
			data <- string(buf[:n])
		}()
		go func() {
			m := uv.Mouse{Button: uv.MouseRight, Y: 1}
			s.SendMouse(uv.MouseClickEvent(m))
			s.SendMouse(uv.MouseMotionEvent(m))
			s.SendMouse(uv.MouseReleaseEvent(m))
		}()
		select {
		case got := <-data:
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		case <-time.After(time.Second):
			t.Fatal("missing right click")
		}
	}
}
