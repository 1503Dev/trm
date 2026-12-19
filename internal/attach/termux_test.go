package attach

import (
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestFullRedrawEnabled(t *testing.T) {
	t.Setenv("WT_SESSION", "test-session")
	t.Setenv("TERMUX_VERSION", "0.119.0")
	t.Setenv("TRM_FULL_REDRAW", "")
	if fullRedrawEnabled() {
		t.Fatal("terminal detection must not force full redraw")
	}
	t.Setenv("TRM_FULL_REDRAW", "1")
	if !fullRedrawEnabled() {
		t.Error("TRM_FULL_REDRAW=1 should force full redraw")
	}
	t.Setenv("TRM_FULL_REDRAW", "off")
	if fullRedrawEnabled() {
		t.Error("TRM_FULL_REDRAW=off should disable full redraw")
	}
}

func TestTermuxTapResize(t *testing.T) {
	ui := &tui{termux: true, root: newTree([]string{"a", "b"}, SplitHorizontal), focus: "a", width: 81, height: 24}
	tap := func(x int) {
		t.Helper()
		m := uv.Mouse{X: x, Y: 4, Button: uv.MouseLeft}
		if !ui.handleDivider(uv.MouseClickEvent(m)) || !ui.handleDivider(uv.MouseReleaseEvent(m)) {
			t.Fatal("tap leaked to pane")
		}
	}
	tap(40)
	if ui.touch.pending == nil {
		t.Fatal("divider should stay highlighted after tap")
	}
	tap(52)
	if ui.touch.pending != nil || ui.drag != nil || ui.focus != "a" || layoutTree(ui.root, 81, 24).panes[0].content.w != 52 {
		t.Fatal("target tap did not finish resize")
	}
	tap(52)
	if _, err := ui.handleEvent(uv.KeyPressEvent{Code: uv.KeyEscape}, nil); err != nil || ui.touch.pending != nil {
		t.Fatal("Esc did not cancel")
	}
	tap(52)
	if !ui.handleDivider(uv.MouseWheelEvent{X: 12, Y: 9, Button: uv.MouseWheelDown}) || layoutTree(ui.root, 81, 24).panes[0].content.w != 51 {
		t.Fatal("up swipe should move selected divider left")
	}
}

func TestTermuxFixedSwipeCoordinates(t *testing.T) {
	ui := &tui{termux: true, root: newTree([]string{"a", "b"}, SplitVertical), focus: "a", width: 81, height: 24}
	now := time.Now()
	m := uv.Mouse{X: 4, Y: 10, Button: uv.MouseWheelDown}
	for i := 0; i < 4; i++ {
		if !ui.swipeDivider(m, now.Add(time.Duration(i)*20*time.Millisecond)) {
			t.Fatal("lost swipe after divider left original position")
		}
	}
	if got := layoutTree(ui.root, 81, 24).panes[0].content.h; got != 7 {
		t.Fatalf("height=%d, want 7", got)
	}
	if ui.swipeDivider(m, now.Add(time.Second)) {
		t.Fatal("stale swipe captured ordinary scrolling")
	}
	ui.termux = false
	if ui.handleDivider(uv.MouseWheelEvent{X: 4, Y: 7, Button: uv.MouseWheelUp}) {
		t.Fatal("desktop wheel should not resize panes")
	}
}
