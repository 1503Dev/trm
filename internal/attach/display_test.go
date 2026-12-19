package attach

import (
	"bytes"
	"testing"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"

	"1503dev/trm/internal/protocol"
)

// Replay actual output, including cursor movement and terminal modes, rather
// than just checking the desired cells in the local window.
func TestDisplayReplay(t *testing.T) {
	const w, h = 12, 3
	var out bytes.Buffer
	scr := uv.NewTerminalScreen(&out, nil)
	scr.EnterAltScreen()
	term := cvt.NewEmulator(w, h)
	defer term.Close()
	ui := &tui{root: newLeaf("s"), focus: "s", screen: scr, width: w, height: h, snapshots: make(map[string]protocol.Snapshot)}
	for i, lines := range [][h]string{
		{"ABCDEFGHIJKL", "repeat", "123456789012"},
		{"AB\u4e2dEFGHIJKL", "repeat", "1234567890\u6587"},
		{"AB\u6587EFGHIJKL", "rep", "1234567890XY"},
		{"ABx\u754cFGHIJKL", "another", ""},
		{"", "another", ""},
		{"", "another", ""},
	} {
		snap := protocol.Snapshot{Name: "s", Cols: w, Rows: h, Cells: make([]protocol.Cell, w*h), CursorVisible: i != 2, CursorX: i + 1, CursorY: i % h}
		for y, line := range lines {
			x := 0
			for _, r := range line {
				width := 1
				if r > 127 {
					width = 2
				}
				snap.Cells[y*w+x] = protocol.Cell{Content: string(r), Width: uint8(width), Attrs: uv.AttrBold}
				x += width
			}
		}
		ui.snapshots["s"] = snap
		out.Reset()
		if err := ui.draw(); err != nil {
			t.Fatal(err)
		}
		if _, err := term.Write(out.Bytes()); err != nil {
			t.Fatal(err)
		}
		checkDisplay(t, term, scr, &out)
		pos := term.CursorPosition()
		if term.CursorHidden() == snap.CursorVisible || (snap.CursorVisible && (pos.X != snap.CursorX || pos.Y != snap.CursorY)) {
			t.Fatalf("frame %d: cursor %+v hidden=%v; bytes %q", i, pos, term.CursorHidden(), out.String())
		}
	}
}

func checkDisplay(t *testing.T, term *cvt.Emulator, scr *uv.TerminalScreen, out *bytes.Buffer) {
	t.Helper()
	for y := 0; y < scr.Height(); y++ {
		for x := 0; x < scr.Width(); x++ {
			got, want := term.CellAt(x, y), scr.CellAt(x, y)
			if !want.Equal(got) {
				t.Fatalf("(%d,%d): got %#v, want %#v; bytes %q", x, y, got, want, out.String())
			}
		}
	}
}

func TestSplitDisplayReplay(t *testing.T) {
	var out bytes.Buffer
	scr := uv.NewTerminalScreen(&out, nil)
	scr.EnterAltScreen()
	scr.SetSynchronizedUpdates(true)
	term := cvt.NewEmulator(41, 6)
	defer term.Close()
	snap := protocol.Snapshot{Cols: 20, Rows: 1, Cells: make([]protocol.Cell, 20)}
	for x := 0; x < 20; x += 2 {
		snap.Cells[x] = protocol.Cell{Content: "\u754c", Width: 2}
	}
	ui := &tui{root: newTree([]string{"a", "b"}, SplitHorizontal), focus: "b", screen: scr, width: 41, height: 6, snapshots: map[string]protocol.Snapshot{"a": snap, "b": snap}}
	draw := func() {
		t.Helper()
		out.Reset()
		if err := ui.draw(); err != nil {
			t.Fatal(err)
		}
		if _, err := term.Write(out.Bytes()); err != nil {
			t.Fatal(err)
		}
		checkDisplay(t, term, scr, &out)
	}
	draw()
	ui.handleDivider(uv.MouseClickEvent{X: 20, Y: 0, Button: uv.MouseLeft})
	ui.handleDivider(uv.MouseMotionEvent{X: 15, Y: 1, Button: uv.MouseLeft})
	draw()
	ui.handleDivider(uv.MouseReleaseEvent{X: 13, Y: 1, Button: uv.MouseLeft})
	draw()
	ui.width, ui.height = 33, 4
	term.Resize(ui.width, ui.height)
	draw()
	ui.applyEnded([]string{"a"})
	draw()
}
