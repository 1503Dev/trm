package attach

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"

	"1503dev/trm/internal/protocol"
)

func TestDesiredMouseMode(t *testing.T) {
	tests := []struct {
		name      string
		root      *node
		focus     string
		mouseMode protocol.MouseMode
		hasSnap   bool
		want      uv.MouseMode
	}{
		{"single no snapshot", newLeaf("a"), "a", 0, false, uv.MouseModeNone},
		{"single none", newLeaf("a"), "a", protocol.MouseModeNone, true, uv.MouseModeNone},
		{"single press clamps to click", newLeaf("a"), "a", protocol.MouseModePress, true, uv.MouseModeClick},
		{"single click", newLeaf("a"), "a", protocol.MouseModeClick, true, uv.MouseModeClick},
		{"single drag", newLeaf("a"), "a", protocol.MouseModeDrag, true, uv.MouseModeDrag},
		{"single motion clamps to drag", newLeaf("a"), "a", protocol.MouseModeMotion, true, uv.MouseModeDrag},
		{"split no snapshot", newTree([]string{"a", "b"}, SplitHorizontal), "a", 0, false, uv.MouseModeClick},
		{"split focused none", newTree([]string{"a", "b"}, SplitHorizontal), "a", protocol.MouseModeNone, true, uv.MouseModeClick},
		{"split focused drag", newTree([]string{"a", "b"}, SplitHorizontal), "a", protocol.MouseModeDrag, true, uv.MouseModeDrag},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tui := &tui{root: tc.root, focus: tc.focus, snapshots: map[string]protocol.Snapshot{}}
			if tc.hasSnap {
				tui.snapshots[tc.focus] = protocol.Snapshot{Name: tc.focus, MouseMode: tc.mouseMode}
			}
			if got := tui.desiredMouseMode(); got != tc.want {
				t.Fatalf("desiredMouseMode() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRouteMouseFocusAndCoordinates(t *testing.T) {
	ui := &tui{
		root:   newTree([]string{"a", "b"}, SplitHorizontal),
		width:  80,
		height: 24,
		focus:  "a",
	}
	click := uv.MouseClickEvent(uv.Mouse{X: 50, Y: 5, Button: uv.MouseLeft})
	name, in, ok := ui.routeMouse(click)
	if !ok || name != "b" {
		t.Fatalf("routeMouse(click) = %q, %+v, %v; want b", name, in, ok)
	}
	if ui.focus != "b" || !ui.dirty {
		t.Errorf("focus=%q dirty=%v, want b and true", ui.focus, ui.dirty)
	}
	if in.Kind != "mouse" || in.Mouse.Action != "click" || in.Mouse.X != 9 || in.Mouse.Y != 5 || in.Mouse.Button != int(uv.MouseLeft) {
		t.Errorf("input = %+v", in)
	}

	// A click on the divider must not switch focus or get forwarded.
	ui = &tui{root: newTree([]string{"a", "b"}, SplitHorizontal), width: 80, height: 24, focus: "a"}
	divider := uv.MouseClickEvent(uv.Mouse{X: 40, Y: 0, Button: uv.MouseLeft})
	if _, _, ok := ui.routeMouse(divider); ok {
		t.Error("mouse click on divider should be ignored")
	}
	if ui.focus != "a" {
		t.Errorf("focus changed to %q by divider click", ui.focus)
	}

	// Wheeling over another pane targets it without moving focus.
	wheel := uv.MouseWheelEvent(uv.Mouse{X: 50, Y: 5, Button: uv.MouseWheelUp})
	name, in, ok = ui.routeMouse(wheel)
	if !ok || name != "b" || ui.focus != "a" {
		t.Fatalf("routeMouse(wheel) = %q focus=%q ok=%v", name, ui.focus, ok)
	}
	if in.Mouse.Action != "wheel" || in.Mouse.X != 9 || in.Mouse.Y != 5 {
		t.Errorf("wheel input = %+v", in)
	}

	// Drag/release events follow the focused pane even when the pointer leaves
	// it, and their coordinates are clamped.
	release := uv.MouseReleaseEvent(uv.Mouse{X: 70, Y: 8, Button: uv.MouseLeft})
	name, in, ok = ui.routeMouse(release)
	if !ok || name != "a" {
		t.Fatalf("routeMouse(release) = %q ok=%v", name, ok)
	}
	pane := layoutTree(ui.root, ui.width, ui.height).panes[0].content
	if in.Mouse.X != pane.w-1 || in.Mouse.Y != 8 {
		t.Errorf("release coords = (%d,%d), want (%d,8)", in.Mouse.X, in.Mouse.Y, pane.w-1)
	}

	// Hover motion outside the focused pane is ignored.
	hover := uv.MouseMotionEvent(uv.Mouse{X: 50, Y: 5, Button: uv.MouseNone})
	if _, _, ok := ui.routeMouse(hover); ok {
		t.Error("hover motion outside focused pane should be ignored")
	}
	// Drag motion outside the focused pane is forwarded to the focused pane.
	drag := uv.MouseMotionEvent(uv.Mouse{X: 50, Y: 5, Button: uv.MouseLeft})
	name, in, ok = ui.routeMouse(drag)
	if !ok || name != "a" || in.Mouse.Action != "motion" {
		t.Fatalf("routeMouse(drag) = %q, %+v, %v", name, in, ok)
	}
}
