package attach

import (
	"os"
	"runtime"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

func isWindowsTerminal() bool {
	return os.Getenv("WT_SESSION") != ""
}

// Full repaint is a compatibility override only. Even terminals that reflow
// on resize can use incremental output between viewport changes.
func fullRedrawEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TRM_FULL_REDRAW"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isTermux() bool {
	return runtime.GOOS == "android" || os.Getenv("TERMUX_VERSION") != "" || os.Getenv("TERMUX_APP_PID") != "" || strings.Contains(os.Getenv("PREFIX"), "com.termux")
}

// Termux sends a tap as press/release at the same location. A finger swipe
// instead generates wheel ticks at a fixed location, with no final release.
type touchResize struct {
	pending *dividerLayout
	moved   bool
	swipe   *dividerLayout
	x, y    int
	last    time.Time
}

func (t *tui) cancelResize() {
	if t.drag != nil || t.touch.pending != nil {
		t.dirty = true
	}
	t.drag = nil
	t.touch = touchResize{}
}

func (t *tui) swipeDivider(m uv.Mouse, now time.Time) bool {
	if m.Button != uv.MouseWheelUp && m.Button != uv.MouseWheelDown {
		return false
	}
	s := &t.touch
	d := s.pending
	if d == nil && m.X == s.x && m.Y == s.y && now.Sub(s.last) < 350*time.Millisecond {
		d = s.swipe
	}
	if d == nil {
		// The first vertical scroll report may already be one row beyond the
		// divider. Prefer an exact hit when multiple dividers are nearby.
		for _, line := range layoutTree(t.root, t.width, t.height).dividers {
			r := line.rect
			if m.X < r.x || m.X >= r.x+r.w {
				continue
			}
			if m.Y >= r.y && m.Y < r.y+r.h {
				d = &line
				break
			}
			if !line.vertical && ((m.Button == uv.MouseWheelDown && m.Y == r.y-1) || (m.Button == uv.MouseWheelUp && m.Y == r.y+1)) {
				d = &line
			}
		}
	}
	if d == nil {
		s.swipe = nil
		return false
	}
	// Android reports wheel-down when the finger moves up. Map the same
	// gesture to left/right on a vertical divider.
	step := 1
	if m.Button == uv.MouseWheelDown {
		step = -1
	}
	if d.move(d.rect.x+step, d.rect.y+step) || s.pending != nil {
		t.dirty = true
	}
	*s = touchResize{swipe: d, x: m.X, y: m.Y, last: now}
	return true
}
