package attach

import (
	"io"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"1503dev/trm/internal/protocol"
)

// Keep the selected pane stable while new snapshots arrive. Positions are
// offsets in the visible pane, not the outer terminal or the snapshot stride.
type selection struct {
	name        string
	snap        protocol.Snapshot
	width       int
	anchor, end int
	dragging    bool
}

func (s *selection) bounds() (int, int) {
	return min(s.anchor, s.end), max(s.anchor, s.end)
}

func (s *selection) contains(x, y, w int) bool {
	if s == nil || s.anchor == s.end {
		return false
	}
	lo, hi := s.bounds()
	pos := y*s.width + x
	return pos <= hi && pos+w > lo
}

func (s *selection) text() string {
	lo, hi := s.bounds()
	var lines []string
	for y := lo / s.width; y <= hi/s.width; y++ {
		var line strings.Builder
		for x := 0; x < min(s.width, s.snap.Cols); x++ {
			idx := y*s.snap.Cols + x
			if idx >= len(s.snap.Cells) {
				break
			}
			cell := s.snap.Cells[idx]
			if cell.Width == 0 || !s.contains(x, y, int(cell.Width)) {
				continue
			}
			if cell.Content == "" {
				line.WriteByte(' ')
			} else {
				line.WriteString(cell.Content)
			}
		}
		lines = append(lines, strings.TrimRight(line.String(), " "))
	}
	return strings.Join(lines, "\n")
}

func (t *tui) clearSelection() {
	if t.selection != nil {
		t.selection = nil
		t.dirty = true
	}
}

func (t *tui) copySelection() {
	text := t.selection.text()
	if text != "" && !writeClipboard(text) && t.raw != nil {
		_, _ = io.WriteString(t.raw, ansi.SetSystemClipboard(text))
	}
	t.clearSelection()
}

// localMouse handles selection in ordinary panes. Applications that request
// mouse tracking own their clicks (including right-click) and drags.
func (t *tui) localMouse(name string, in *protocol.Input) bool {
	m := in.Mouse
	snap, ok := t.snapshots[name]
	if !ok {
		return false
	}
	s := t.selection
	if m.Action == "click" {
		if m.Button == int(uv.MouseRight) && snap.MouseMode == protocol.MouseModeNone && s != nil && s.name == name && s.anchor != s.end {
			t.copySelection()
			return true
		}
		t.clearSelection()
		if snap.MouseMode != protocol.MouseModeNone {
			return false
		}
		switch uv.MouseButton(m.Button) {
		case uv.MouseLeft:
			r, ok := layoutTree(t.root, t.width, t.height).paneRect(name)
			if !ok {
				return true
			}
			pos := m.Y*r.w + m.X
			t.selection = &selection{name: name, snap: snap, width: r.w, anchor: pos, end: pos, dragging: true}
			return true
		case uv.MouseRight:
			if text := readClipboard(); text != "" {
				*in = protocol.Input{Kind: "paste", Text: text}
				return false
			}
			return true
		}
	}
	if s != nil && s.dragging && s.name == name && (m.Action == "motion" || m.Action == "release") && (m.Button == int(uv.MouseLeft) || m.Button == int(uv.MouseNone)) {
		s.end = m.Y*s.width + m.X
		t.dirty = true
		if m.Action == "release" {
			s.dragging = false
			if s.anchor == s.end {
				t.clearSelection()
			}
		}
		return true
	}
	return snap.MouseMode == protocol.MouseModeNone
}
