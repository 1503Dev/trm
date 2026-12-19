package attach

import (
	"image/color"
	"io"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"1503dev/trm/internal/i18n"
	"1503dev/trm/internal/protocol"
)

type sizePair struct {
	cols int
	rows int
}

// tui is the client-side attach screen state.
type tui struct {
	root       *node
	focus      string
	width      int
	height     int
	snapshots  map[string]protocol.Snapshot
	sentSizes  map[string]sizePair
	ended      []string
	drag       *dividerLayout
	termux     bool
	touch      touchResize
	selection  *selection
	screen     *uv.TerminalScreen
	raw        io.Writer
	dirty      bool
	painted    []paneFrame
	display    displayState
	fullRedraw bool
}

var (
	statusStyle   = uv.Style{Attrs: uv.AttrReverse}
	dividerStyle  = uv.Style{Attrs: uv.AttrFaint}
	tooSmallStyle = uv.Style{Attrs: uv.AttrBold | uv.AttrReverse}
)

// Snapshots are immutable. A new cell slice, pane rectangle or selection
// invalidates just that pane, even when several sessions share a version.
type paneFrame struct {
	paneLayout
	first  *protocol.Cell
	lo, hi int
}

// draw updates the retained screen and flushes the diff to the terminal.
func (t *tui) draw() error {
	scr := t.screen
	if scr == nil || t.width <= 0 || t.height <= 0 {
		return nil
	}
	if t.fullRedraw || scr.Width() != t.width || scr.Height() != t.height {
		// A viewport change may reflow old rows. Invalidate both caches.
		scr.Resize(t.width, t.height)
		t.painted = nil
		t.display = displayState{}
	}
	t.syncMouse(scr)

	l := layoutTree(t.root, t.width, t.height)
	if !l.ok {
		t.painted = nil
		fillRect(scr, rect{w: t.width, h: t.height}, " ", uv.Style{})
		t.hideCursor(scr)
		drawCentered(scr, t.height/2, t.width, i18n.T("status.tooSmall"), tooSmallStyle)
		return t.flush(scr)
	}

	if t.root.leafCount() > 1 {
		for _, d := range l.dividers {
			t.drawDivider(scr, d)
		}
	}

	if len(t.painted) != len(l.panes) {
		t.painted = make([]paneFrame, len(l.panes))
	}
	for i, p := range l.panes {
		snap := t.snapshots[p.name]
		frame := paneFrame{paneLayout: p}
		var sel *selection
		if t.selection != nil && t.selection.name == p.name {
			sel = t.selection
			snap = sel.snap
			frame.lo, frame.hi = sel.bounds()
		}
		if len(snap.Cells) > 0 {
			frame.first = &snap.Cells[0]
		}
		if t.painted[i] != frame {
			drawSnapshot(scr, p.content, snap, sel)
			t.painted[i] = frame
		}
	}

	if l.status.h > 0 {
		t.drawStatus(scr, l.status)
	}
	t.updateCursor(scr, l)
	return t.flush(scr)
}

// syncMouse enables mouse tracking when the focused application uses the
// mouse. Split mode also tracks drags for resizing panes. In single-pane mode
// with a normal application, native selection and scrolling stay available.
func (t *tui) syncMouse(scr *uv.TerminalScreen) {
	mode := t.desiredMouseMode()
	if mode == uv.MouseModeNone {
		if scr.MouseMode() != uv.MouseModeNone {
			scr.SetMouseMode(uv.MouseModeNone)
		}
		return
	}
	if scr.MouseEncoding() != uv.MouseEncodingSGR {
		scr.SetMouseEncoding(uv.MouseEncodingSGR)
	}
	if scr.MouseMode() != mode {
		// Encoding a non-none mode only enables that mode. Reset first when
		// switching granularity so the outer terminal does not keep reporting
		// a previously enabled, more permissive mode.
		if scr.MouseMode() != uv.MouseModeNone {
			scr.SetMouseMode(uv.MouseModeNone)
		}
		scr.SetMouseMode(mode)
	}
}

// desiredMouseMode maps the focused application's mouse tracking mode to the
// outer terminal's tracking mode. Split mode needs button motion even for
// a click-only application.
//
// Only DEC modes 1000 (click) and 1002 (button-event/drag) are used. Termux
// and some other restricted terminals ignore press-only mode 9 and any-motion
// mode 1003, which would suppress all mouse events, including focus clicks.
// Hover motion and press-only reporting are therefore sacrificed for
// compatibility.
func (t *tui) desiredMouseMode() uv.MouseMode {
	if t.root.leafCount() > 1 {
		return uv.MouseModeDrag
	}
	mode := uv.MouseModeNone
	if snap, ok := t.snapshots[t.focus]; ok {
		switch snap.MouseMode {
		case protocol.MouseModePress, protocol.MouseModeClick:
			mode = uv.MouseModeClick
		case protocol.MouseModeDrag, protocol.MouseModeMotion:
			mode = uv.MouseModeDrag
		}
	}
	return mode
}

func (t *tui) drawStatus(scr *uv.TerminalScreen, r rect) {
	fillRect(scr, r, " ", statusStyle)
	drawText(scr, r.x+1, r.y, r.x+r.w, t.statusText(), statusStyle)
}

func (t *tui) drawDivider(scr *uv.TerminalScreen, d dividerLayout) {
	ch := "─"
	if d.vertical {
		ch = "│"
	}
	style := dividerStyle
	active := t.drag
	if active == nil {
		active = t.touch.pending
	}
	if active != nil && active.parent == d.parent && active.index == d.index {
		style = uv.Style{Attrs: uv.AttrReverse}
	}
	fillRect(scr, d.rect, ch, style)
}

func (t *tui) statusText() string {
	if t.touch.pending != nil {
		return i18n.T("status.resize")
	}
	focus := "-"
	if t.focus != "" {
		focus = t.focus
	}
	parts := []string{"trm", i18n.T("status.focus", focus)}
	if t.root.leafCount() > 1 {
		parts = append(parts, i18n.T("status.next"))
	}
	parts = append(parts, i18n.T("status.detach"))
	return strings.Join(parts, "  ")
}

func (t *tui) hideCursor(scr *uv.TerminalScreen) {
	if scr.CursorVisible() {
		t.display.cursorChanged = true
		scr.HideCursor()
	}
}

func (t *tui) updateCursor(scr *uv.TerminalScreen, l layout) {
	if t.focus == "" || (t.selection != nil && t.selection.anchor != t.selection.end) {
		t.hideCursor(scr)
		return
	}
	snap, ok := t.snapshots[t.focus]
	if !ok || !snap.CursorVisible {
		t.hideCursor(scr)
		return
	}
	p, ok := l.paneRect(t.focus)
	if !ok {
		t.hideCursor(scr)
		return
	}
	if snap.CursorX < 0 || snap.CursorY < 0 ||
		snap.CursorX >= snap.Cols || snap.CursorY >= snap.Rows ||
		snap.CursorX >= p.w || snap.CursorY >= p.h {
		t.hideCursor(scr)
		return
	}
	x, y := p.x+snap.CursorX, p.y+snap.CursorY
	if !scr.CursorVisible() {
		scr.ShowCursor()
		t.display.cursorChanged = true
	}
	// Keep positioning in the same output batch as the row updates. Leaving
	// UV's cursor coordinates unset prevents a second, relative move at Flush.
	if t.display.x != x || t.display.y != y {
		t.display.x, t.display.y = x, y
		t.display.cursorChanged = true
	}
	shape := uv.CursorBlock
	switch snap.CursorStyle {
	case 1:
		shape = uv.CursorUnderline
	case 2:
		shape = uv.CursorBar
	}
	curShape, curBlink := scr.CursorStyle()
	if curShape != shape || curBlink != snap.CursorBlink {
		scr.SetCursorStyle(shape, snap.CursorBlink)
	}
}

func fillRect(scr *uv.TerminalScreen, r rect, content string, style uv.Style) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	for y := r.y; y < r.y+r.h; y++ {
		for x := r.x; x < r.x+r.w; x++ {
			cell := uv.Cell{Content: content, Width: 1, Style: style}
			scr.SetCell(x, y, &cell)
		}
	}
}

func drawText(scr *uv.TerminalScreen, x, y, maxX int, text string, style uv.Style) {
	for _, r := range text {
		w := runewidth.RuneWidth(r)
		if w <= 0 {
			continue
		}
		if x+w > maxX {
			break
		}
		cell := uv.Cell{Content: string(r), Width: w, Style: style}
		scr.SetCell(x, y, &cell)
		x += w
	}
}

func drawCentered(scr *uv.TerminalScreen, line, maxX int, text string, style uv.Style) {
	w := runewidth.StringWidth(text)
	x := (maxX - w) / 2
	if x < 0 {
		x = 0
	}
	drawText(scr, x, line, maxX, text, style)
}

func drawSnapshot(scr *uv.TerminalScreen, r rect, snap protocol.Snapshot, sel *selection) {
	// Explicitly blank uncovered cells when a snapshot is smaller than its
	// pane, or when a wide glyph is clipped by a moving divider.
	for y := 0; y < r.h; y++ {
		for x := 0; x < r.w; {
			cell := uv.EmptyCell
			idx := y*snap.Cols + x
			if y < snap.Rows && x < snap.Cols && idx < len(snap.Cells) {
				c := snap.Cells[idx]
				w := int(c.Width)
				if w > 0 && x+w <= min(r.w, snap.Cols) {
					cell.Width = w
					cell.Style = styleFromWire(c)
					if c.Content != "" {
						cell.Content = c.Content
					}
					if sel.contains(x, y, w) {
						cell.Style.Attrs ^= uv.AttrReverse
					}
				}
			}
			if !cell.Equal(scr.CellAt(r.x+x, r.y+y)) {
				scr.SetCell(r.x+x, r.y+y, &cell)
			}
			x += cell.Width
		}
	}
}

func styleFromWire(c protocol.Cell) uv.Style {
	return uv.Style{
		Fg:             colorFromWire(c.Fg),
		Bg:             colorFromWire(c.Bg),
		UnderlineColor: colorFromWire(c.ULColor),
		Underline:      uv.Underline(c.Underline),
		Attrs:          c.Attrs,
	}
}

func colorFromWire(c protocol.Color) color.Color {
	switch c.Kind {
	case protocol.ColorBasic:
		return ansi.BasicColor(c.V)
	case protocol.ColorIndexed:
		return ansi.IndexedColor(c.V)
	case protocol.ColorRGB:
		return ansi.RGBColor{
			R: uint8(c.V >> 16),
			G: uint8(c.V >> 8),
			B: uint8(c.V),
		}
	default:
		return nil
	}
}
