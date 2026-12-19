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
		{"split no snapshot", newTree([]string{"a", "b"}, SplitHorizontal), "a", 0, false, uv.MouseModeDrag},
		{"split focused none", newTree([]string{"a", "b"}, SplitHorizontal), "a", protocol.MouseModeNone, true, uv.MouseModeDrag},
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

func TestDragDivider(t *testing.T) {
	ui := &tui{root: newTree([]string{"a", "b", "c"}, SplitHorizontal), width: 62, height: 20, focus: "c"}
	if ui.handleDivider(uv.MouseClickEvent{X: 1, Y: 1, Button: uv.MouseLeft}) ||
		ui.handleDivider(uv.MouseMotionEvent{X: 20, Y: 1, Button: uv.MouseLeft}) {
		t.Fatal("drag starting in a pane was captured")
	}
	if !ui.handleDivider(uv.MouseClickEvent{X: 20, Y: 5, Button: uv.MouseLeft}) ||
		!ui.handleDivider(uv.MouseMotionEvent{X: 30, Y: 8, Button: uv.MouseLeft}) {
		t.Fatal("divider drag was not captured")
	}
	check := func(width int, want ...int) {
		t.Helper()
		l := layoutTree(ui.root, width, ui.height)
		if !l.ok || len(l.panes) != len(want) {
			t.Fatalf("invalid layout: %+v", l)
		}
		for i, w := range want {
			if got := l.panes[i].content.w; got != w {
				t.Fatalf("pane %d width = %d, want %d", i, got, w)
			}
		}
	}
	check(62, 30, 10, 20)
	if !ui.handleDivider(uv.MouseReleaseEvent{X: 25, Y: 8, Button: uv.MouseLeft}) || ui.drag != nil || ui.focus != "c" {
		t.Fatal("release should finish the drag without changing focus")
	}
	check(62, 25, 15, 20)
	check(5, 1, 1, 1)
	check(122, 50, 30, 40)
	ui.applyEnded([]string{"b"})
	check(46, 25, 20)
}

func TestNestedDividerLimits(t *testing.T) {
	root := newTree([]string{"a", "b"}, SplitVertical)
	root, _ = replaceLeaf(root, "b", SplitVertical, []string{"c", "d"})
	ui := &tui{root: root, width: 40, height: 24, focus: "a"}
	for _, ev := range []uv.MouseEvent{
		uv.MouseClickEvent{X: 10, Y: 11, Button: uv.MouseLeft},
		uv.MouseMotionEvent{X: 0, Y: 23, Button: uv.MouseLeft},
		uv.MouseReleaseEvent{X: 0, Y: 23, Button: uv.MouseLeft},
	} {
		if !ui.handleDivider(ev) {
			t.Fatalf("not captured: %v", ev)
		}
	}
	l := layoutTree(root, 40, 24)
	if !l.ok || l.panes[0].content.h != 19 || l.panes[1].content.h != 1 || l.panes[2].content.h != 1 {
		t.Fatalf("drag must leave room for nested panes and their divider: %+v", l)
	}
}

func TestPaneSelectionAndRightClick(t *testing.T) {
	ui := &tui{width: 11, height: 4, root: newTree([]string{"app", "shell"}, SplitHorizontal), focus: "app", snapshots: map[string]protocol.Snapshot{
		"app": {MouseMode: protocol.MouseModeClick},
		"shell": {Cols: 5, Rows: 2, Cells: []protocol.Cell{
			{Content: "A", Width: 1}, {Content: "\u4e2d", Width: 2}, {}, {Content: "B", Width: 1}, {Width: 1},
			{Content: "C", Width: 1}, {Content: "D", Width: 1},
		}},
	}}
	for _, ev := range []uv.MouseEvent{
		uv.MouseClickEvent{X: 7, Y: 1, Button: uv.MouseLeft},
		uv.MouseMotionEvent{X: 8, Y: 0, Button: uv.MouseLeft},
		uv.MouseReleaseEvent{X: 8, Y: 0, Button: uv.MouseLeft},
	} {
		if err := ui.handleMouse(ev, nil); err != nil {
			t.Fatal(err)
		}
	}
	if ui.selection == nil || ui.selection.dragging || ui.selection.text() != "\u4e2dB\nCD" {
		t.Fatalf("wrong reverse selection: %+v", ui.selection)
	}
	for _, ev := range []uv.MouseEvent{uv.MouseClickEvent{X: 2, Y: 1, Button: uv.MouseRight}, uv.MouseReleaseEvent{X: 2, Y: 1, Button: uv.MouseRight}} {
		name, in, ok := ui.routeMouse(ev)
		if !ok || name != "app" || ui.localMouse(name, &in) || in.Mouse.Button != int(uv.MouseRight) || in.Mouse.X != 2 || in.Mouse.Y != 1 {
			t.Fatalf("right click not routed: %+v", in)
		}
	}
	if ui.selection != nil {
		t.Fatal("selection should clear on focus change")
	}
}
