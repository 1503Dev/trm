package attach

import (
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// displayState tracks the physical screen separately from the desired cells.
// Each changed run starts at an absolute column, so a soft wrap or a terminal
// with different glyph widths cannot shift subsequent runs or rows.
type displayState struct {
	cells         []uv.Cell
	x, y          int
	cursorChanged bool
}

func (t *tui) flush(scr *uv.TerminalScreen) error {
	d := &t.display
	w, h := scr.Width(), scr.Height()
	reset := d.cells == nil
	if reset {
		d.cells = make([]uv.Cell, w*h)
		for i := range d.cells {
			d.cells[i] = uv.EmptyCell
		}
		scr.WriteString(ansi.ResetStyle + ansi.EraseEntireScreen)
	}
	changed := false
	for y := 0; y < h; y++ {
		row := d.cells[y*w : (y+1)*w]
		for x := 0; x < w; {
			cell := scr.CellAt(x, y)
			if row[x].Equal(cell) {
				x++
				continue
			}
			changed = true
			start := x
			for x < w {
				cell = scr.CellAt(x, y)
				if row[x].Equal(cell) {
					break
				}
				// Keep a wide glyph and its continuation cells together, even
				// when only the leading cell changed (e.g. Chinese to Chinese).
				row[x] = *cell
				next := min(w, x+max(1, cell.Width))
				clear(row[x+1 : next])
				x = next
			}
			scr.WriteString(ansi.CursorPosition(start+1, y+1))
			// Only writes reaching the right margin can leave a pending wrap.
			// Cancel it before another printable character can scroll the screen.
			if x == w {
				scr.WriteString(ansi.ResetModeAutoWrap)
			}
			scr.WriteString(uv.Line(row[start:x]).Render())
			if x == w {
				scr.WriteString(ansi.SetModeAutoWrap)
			}
		}
	}
	if scr.CursorVisible() && (changed || reset || d.cursorChanged) {
		scr.WriteString(ansi.CursorPosition(d.x+1, d.y+1))
	}
	d.cursorChanged = false
	if err := scr.Flush(); err != nil {
		d.cells = nil
		return err
	}
	return nil
}
