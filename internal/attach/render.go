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
	root      *node
	focus     string
	width     int
	height    int
	snapshots map[string]protocol.Snapshot
	sentSizes map[string]sizePair
	ended     []string
	screen    *uv.TerminalScreen
	raw       io.Writer
	dirty     bool
	// fullRedraw paints every frame from scratch on terminals (notably
	// Termux) whose screen can drift from the renderer's incremental model.
	fullRedraw bool
}

var (
	statusStyle   = uv.Style{Attrs: uv.AttrReverse}
	dividerStyle  = uv.Style{Attrs: uv.AttrFaint}
	tooSmallStyle = uv.Style{Attrs: uv.AttrBold | uv.AttrReverse}
)

// draw paints the whole UI and flushes the diff to the terminal.
func (t *tui) draw() error {
	scr := t.screen
	if scr == nil || t.width <= 0 || t.height <= 0 {
		return nil
	}
	if t.fullRedraw {
		// TerminalScreen.Resize also invalidates the renderer's cursor and
		// schedules a full erase/repaint, which resynchronizes its model with
		// what Termux actually shows.
		scr.Resize(t.width, t.height)
	}
	t.syncMouse(scr)

	// Start every frame from unstyled blank cells so content from a previous
	// frame cannot leak through.
	blank := uv.EmptyCell
	for y := 0; y < t.height; y++ {
		for x := 0; x < t.width; x++ {
			scr.SetCell(x, y, &blank)
		}
	}

	l := layoutTree(t.root, t.width, t.height)
	if !l.ok {
		t.hideCursor(scr)
		drawCentered(scr, t.height/2, t.width, i18n.T("status.tooSmall"), tooSmallStyle)
		scr.Render()
		return t.flush(scr)
	}

	if t.root.leafCount() > 1 {
		for _, d := range l.dividers {
			t.drawDivider(scr, d)
		}
	}

	for _, p := range l.panes {
		if snap, ok := t.snapshots[p.name]; ok {
			drawSnapshot(scr, p.content, snap)
		}
	}

	if l.status.h > 0 {
		t.drawStatus(scr, l.status)
	}
	t.updateCursor(scr, l)
	scr.Render()
	return t.flush(scr)
}

// syncMouse enables mouse tracking when the focused application uses the
// mouse. Split mode additionally keeps click tracking on so a click can focus
// a pane. In single-pane mode with a normal application, the terminal's own
// text selection and scrolling stay available.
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
// outer terminal's tracking mode. Without a mouse-aware focused application,
// split mode still needs clicks to switch panes.
//
// Only DEC modes 1000 (click) and 1002 (button-event/drag) are used. Termux
// and some other restricted terminals ignore press-only mode 9 and any-motion
// mode 1003, which would suppress all mouse events, including focus clicks.
// Hover motion and press-only reporting are therefore sacrificed for
// compatibility.
func (t *tui) desiredMouseMode() uv.MouseMode {
	mode := uv.MouseModeNone
	if snap, ok := t.snapshots[t.focus]; ok {
		switch snap.MouseMode {
		case protocol.MouseModePress, protocol.MouseModeClick:
			mode = uv.MouseModeClick
		case protocol.MouseModeDrag, protocol.MouseModeMotion:
			mode = uv.MouseModeDrag
		}
	}
	if mode == uv.MouseModeNone && t.root.leafCount() > 1 {
		mode = uv.MouseModeClick
	}
	return mode
}

// flush writes the frame and then places the cursor with an absolute CUP
// sequence. Some terminals (notably Termux) can end up with a stale cursor
// position after relative cursor movements near soft-wrap boundaries. The
// renderer's logical position already matches the target, so an absolute
// move keeps both sides in sync.
func (t *tui) flush(scr *uv.TerminalScreen) error {
	if err := scr.Flush(); err != nil {
		return err
	}
	if t.raw == nil || !scr.CursorVisible() {
		return nil
	}
	x, y := scr.CursorPosition()
	if x < 0 || y < 0 {
		return nil
	}
	_, err := io.WriteString(t.raw, ansi.CursorPosition(x+1, y+1))
	return err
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
	fillRect(scr, d.rect, ch, dividerStyle)
}

func (t *tui) statusText() string {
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
		scr.HideCursor()
	}
}

func (t *tui) updateCursor(scr *uv.TerminalScreen, l layout) {
	if t.focus == "" {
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
	if !scr.CursorVisible() {
		scr.ShowCursor()
	}
	scr.SetCursorPosition(p.x+snap.CursorX, p.y+snap.CursorY)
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

func drawSnapshot(scr *uv.TerminalScreen, r rect, snap protocol.Snapshot) {
	if snap.Cols <= 0 || snap.Rows <= 0 || len(snap.Cells) == 0 {
		return
	}
	cols := min(snap.Cols, r.w)
	rows := min(snap.Rows, r.h)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; {
			idx := y*snap.Cols + x
			if idx < 0 || idx >= len(snap.Cells) {
				break
			}
			c := snap.Cells[idx]
			if c.Width == 0 {
				x++
				continue
			}
			w := int(c.Width)
			if w < 1 {
				w = 1
			}
			if x+w > cols {
				x++
				continue
			}
			content := c.Content
			if content == "" {
				content = " "
			}
			cell := uv.Cell{
				Content: content,
				Width:   w,
				Style:   styleFromWire(c),
			}
			scr.SetCell(r.x+x, r.y+y, &cell)
			x += w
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
