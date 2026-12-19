// Package attach implements the interactive client that displays one or more
// sessions in the terminal.
package attach

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"golang.org/x/term"

	"1503dev/trm/internal/client"
	"1503dev/trm/internal/i18n"
	"1503dev/trm/internal/protocol"
	"1503dev/trm/internal/uierr"
)

type result struct {
	detached bool
	ended    []string
	errMsg   string
}

type action int

const (
	actionNone action = iota
	actionDetach
	actionEnded
)

type serverEvent struct {
	msg *protocol.Message
	err error
}

type rawWriter func([]byte) (int, error)

func (f rawWriter) Write(p []byte) (int, error) {
	return f(p)
}

// Run attaches to names in direction. It prints the detach/end message after
// restoring the terminal and returns the process exit code.
func Run(names []string, dir Direction) int {
	res := run(names, dir)
	if res.errMsg != "" {
		fmt.Fprintln(os.Stderr, res.errMsg)
		return 1
	}
	if res.detached {
		fmt.Fprintln(os.Stdout, i18n.T("attach.detached"))
		return 0
	}
	if len(res.ended) > 0 {
		if len(res.ended) == 1 {
			fmt.Fprintf(os.Stdout, i18n.T("attach.sessionEnded")+"\n", res.ended[0])
		} else {
			fmt.Fprintln(os.Stdout, i18n.T("attach.allEnded"))
		}
	}
	return 0
}

func run(names []string, dir Direction) result {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return result{errMsg: i18n.T("err.attachNotTTY")}
	}

	width, height := terminalSize()
	root := newTree(names, dir)
	l := layoutTree(root, width, height)
	if !l.ok {
		return result{errMsg: i18n.T("err.terminalTooSmall")}
	}
	views := make([]protocol.View, 0, len(names))
	for _, p := range l.panes {
		cols, rows := clampSize(p.content.w, p.content.h)
		views = append(views, protocol.View{Name: p.name, Cols: cols, Rows: rows})
	}

	c, err := client.Open()
	if err != nil {
		if errors.Is(err, client.ErrNoDaemon) {
			return result{errMsg: fmt.Sprintf(i18n.T("err.sessionNotFound"), names[0])}
		}
		return result{errMsg: fmt.Sprintf(i18n.T("err.daemonConnect"), err)}
	}
	defer c.Close()

	if err := c.Send(&protocol.Message{Type: protocol.TypeAttach, Views: views}); err != nil {
		return result{errMsg: fmt.Sprintf(i18n.T("err.connectionLost"), err)}
	}
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	ack, err := c.Recv()
	if err != nil {
		return result{errMsg: fmt.Sprintf(i18n.T("err.connectionLost"), err)}
	}
	_ = c.SetReadDeadline(time.Time{})
	if !ack.OK {
		return result{errMsg: uierr.Describe(ack, names[0]).Error()}
	}

	t := uv.DefaultTerminal()
	if err := t.Start(); err != nil {
		return result{errMsg: fmt.Sprintf(i18n.T("err.startTerminal"), err)}
	}
	defer t.Stop()

	scr := t.Screen()
	if isWindowsTerminal() {
		// Present each batch of changes atomically with DEC 2026.
		scr.SetSynchronizedUpdates(true)
	}
	scr.EnterAltScreen()

	ui := &tui{
		root:       root,
		focus:      names[0],
		width:      width,
		height:     height,
		snapshots:  make(map[string]protocol.Snapshot, len(names)),
		sentSizes:  make(map[string]sizePair, len(views)),
		screen:     scr,
		raw:        rawWriter(t.Write),
		fullRedraw: fullRedrawEnabled(),
		termux:     isTermux(),
	}
	for _, v := range views {
		ui.sentSizes[v.Name] = sizePair{cols: v.Cols, rows: v.Rows}
	}

	serverEvents := make(chan serverEvent, 16)
	stopReader := make(chan struct{})
	defer close(stopReader)
	go func() {
		for {
			m, err := c.Recv()
			select {
			case serverEvents <- serverEvent{msg: m, err: err}:
			case <-stopReader:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	ui.dirty = true
	if err := ui.draw(); err != nil {
		return result{errMsg: fmt.Sprintf(i18n.T("err.internal"), err)}
	}
	ui.dirty = false

	// Windows buffer-size events can be missed, especially with VT input.
	// Check the visible viewport even while both input and output are idle.
	var sizeTicks <-chan time.Time
	if runtime.GOOS == "windows" {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		sizeTicks = ticker.C
	}

	events := t.Events()
	for {
		select {
		case <-sizeTicks:
			w, h := terminalSize()
			if err := ui.resize(w, h, c); err != nil {
				return result{errMsg: fmt.Sprintf(i18n.T("err.connectionLost"), err)}
			}
		case ev := <-events:
			act, err := ui.handleEvent(ev, c)
			if err != nil {
				return result{errMsg: fmt.Sprintf(i18n.T("err.connectionLost"), err)}
			}
			switch act {
			case actionDetach:
				return result{detached: true}
			case actionEnded:
				return result{ended: append([]string(nil), ui.ended...)}
			}
		case se := <-serverEvents:
			if se.err != nil {
				return result{errMsg: fmt.Sprintf(i18n.T("err.connectionLost"), se.err)}
			}
			allEnded, err := ui.handleServer(se.msg, c)
			if err != nil {
				return result{errMsg: fmt.Sprintf(i18n.T("err.connectionLost"), err)}
			}
			if se.msg != nil && se.msg.Type == protocol.TypeDetach && ui.root == nil {
				return result{detached: true}
			}
			if allEnded {
				return result{ended: append([]string(nil), ui.ended...)}
			}
		}

		if ui.dirty {
			if err := ui.draw(); err != nil {
				return result{errMsg: fmt.Sprintf(i18n.T("err.internal"), err)}
			}
			ui.dirty = false
		}
	}
}

func (t *tui) handleEvent(ev uv.Event, c *client.Client) (action, error) {
	switch ev := ev.(type) {
	case uv.MultiEvent:
		for _, sub := range ev {
			act, err := t.handleEvent(sub, c)
			if err != nil || act != actionNone {
				return act, err
			}
		}
	case uv.WindowSizeEvent:
		// Windows reports the buffer size, which can include scrollback.
		if runtime.GOOS == "windows" {
			ev.Width, ev.Height = terminalSize()
		}
		return actionNone, t.resize(ev.Width, ev.Height, c)
	case uv.KeyPressEvent:
		k := ev.Key()
		if t.touch.pending != nil || t.touch.swipe != nil {
			pending := t.touch.pending != nil
			t.cancelResize()
			if pending && k.Code == uv.KeyEscape {
				return actionNone, nil
			}
		}
		if s := t.selection; s != nil && s.anchor != s.end {
			if k.Mod&uv.ModCtrl != 0 && (k.Code == 'c' || k.Code == 'C') {
				t.copySelection()
				return actionNone, nil
			}
			if k.Code == uv.KeyEscape {
				t.clearSelection()
				return actionNone, nil
			}
		}
		t.clearSelection()
		if isDetachKey(k) {
			return actionDetach, nil
		}
		if t.root.leafCount() > 1 && isNextPaneKey(k) {
			t.cycleFocus()
			t.dirty = true
			return actionNone, nil
		}
		if t.focus == "" {
			return actionNone, nil
		}
		in := &protocol.Input{
			Kind: "key",
			Key:  protocol.KeyEvent{Code: int32(k.Code), Text: k.Text, Mod: int(k.Mod)},
		}
		if err := c.Send(&protocol.Message{Type: protocol.TypeInput, Name: t.focus, Input: in}); err != nil {
			return actionNone, err
		}
	case uv.PasteEvent:
		t.clearSelection()
		if t.focus == "" {
			return actionNone, nil
		}
		in := &protocol.Input{Kind: "paste", Text: ev.Content}
		if err := c.Send(&protocol.Message{Type: protocol.TypeInput, Name: t.focus, Input: in}); err != nil {
			return actionNone, err
		}
	case uv.MouseEvent:
		if err := t.handleMouse(ev, c); err != nil {
			return actionNone, err
		}
	}
	return actionNone, nil
}

func (t *tui) handleMouse(ev uv.MouseEvent, c *client.Client) error {
	if t.handleDivider(ev) {
		t.clearSelection()
		return t.syncSize(c)
	}
	name, in, ok := t.routeMouse(ev)
	if !ok || t.localMouse(name, &in) {
		return nil
	}
	return c.Send(&protocol.Message{Type: protocol.TypeInput, Name: name, Input: &in})
}

// handleDivider captures a left-button gesture only if it starts on a divider.
// A drag started inside a pane remains owned by its application.
func (t *tui) handleDivider(ev uv.MouseEvent) bool {
	m := ev.Mouse()
	switch ev.(type) {
	case uv.MouseWheelEvent:
		return t.termux && t.drag == nil && !t.root.isLeaf() && t.swipeDivider(m, time.Now())
	case uv.MouseClickEvent:
		if m.Button != uv.MouseLeft || t.root.isLeaf() {
			return false
		}
		pending := t.touch.pending
		t.cancelResize()
		if pending != nil {
			// Consume both halves of the target tap, including its release.
			t.drag = pending
			t.touch.moved = true
			return true
		}
		for _, d := range layoutTree(t.root, t.width, t.height).dividers {
			r := d.rect
			if m.X >= r.x && m.X < r.x+r.w && m.Y >= r.y && m.Y < r.y+r.h {
				t.drag = &d
				t.dirty = true
				return true
			}
		}
	case uv.MouseMotionEvent, uv.MouseReleaseEvent:
		d := t.drag
		if d == nil || (m.Button != uv.MouseLeft && m.Button != uv.MouseNone) {
			return false
		}
		if d.move(m.X, m.Y) {
			t.touch.moved = true
			t.dirty = true
		}
		if _, released := ev.(uv.MouseReleaseEvent); released {
			tap := t.termux && !t.touch.moved
			t.cancelResize()
			if tap {
				t.touch.pending = d
			}
		}
		return true
	}
	return false
}

// routeMouse maps an outer-terminal mouse event to the pane and session it
// belongs to. Clicks switch focus when needed; wheel events go to the pane
// under the pointer without changing focus; drags/releases follow the focused
// pane. Coordinates are translated to the inner session's screen.
func (t *tui) routeMouse(ev uv.MouseEvent) (string, protocol.Input, bool) {
	action := ""
	switch ev.(type) {
	case uv.MouseClickEvent:
		action = "click"
	case uv.MouseReleaseEvent:
		action = "release"
	case uv.MouseWheelEvent:
		action = "wheel"
	case uv.MouseMotionEvent:
		action = "motion"
	default:
		return "", protocol.Input{}, false
	}

	m := ev.Mouse()
	l := layoutTree(t.root, t.width, t.height)
	if !l.ok {
		return "", protocol.Input{}, false
	}

	var (
		name string
		r    rect
	)
	switch action {
	case "click":
		idx := l.paneAt(m.X, m.Y)
		if idx < 0 {
			return "", protocol.Input{}, false
		}
		name, r = l.panes[idx].name, l.panes[idx].content
		if name != t.focus {
			t.focus = name
			t.dirty = true
		}
	case "wheel":
		idx := l.paneAt(m.X, m.Y)
		if idx < 0 {
			return "", protocol.Input{}, false
		}
		name, r = l.panes[idx].name, l.panes[idx].content
	case "release":
		if t.focus == "" {
			return "", protocol.Input{}, false
		}
		var ok bool
		r, ok = l.paneRect(t.focus)
		if !ok {
			return "", protocol.Input{}, false
		}
		name = t.focus
	case "motion":
		if t.focus == "" {
			return "", protocol.Input{}, false
		}
		var ok bool
		r, ok = l.paneRect(t.focus)
		if !ok {
			return "", protocol.Input{}, false
		}
		name = t.focus
		// Hover motion (no button held) only applies inside the focused pane;
		// drag motion follows the focus even if the pointer leaves it.
		if m.Button == uv.MouseNone {
			if idx := l.paneAt(m.X, m.Y); idx < 0 || l.panes[idx].name != name {
				return "", protocol.Input{}, false
			}
		}
	default:
		return "", protocol.Input{}, false
	}

	x, y := m.X-r.x, m.Y-r.y
	if x < 0 {
		x = 0
	} else if x >= r.w {
		x = r.w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= r.h {
		y = r.h - 1
	}
	return name, protocol.Input{
		Kind: "mouse",
		Mouse: protocol.MouseEvent{
			Action: action,
			X:      x,
			Y:      y,
			Button: int(m.Button),
			Mod:    int(m.Mod),
		},
	}, true
}

func (t *tui) handleServer(m *protocol.Message, c *client.Client) (bool, error) {
	if m == nil {
		return false, nil
	}
	switch m.Type {
	case protocol.TypeScreen:
		for _, snap := range m.Snapshots {
			if t.hasName(snap.Name) {
				t.snapshots[snap.Name] = snap
				t.dirty = true
			}
		}
	case protocol.TypeEnded:
		all := t.applyEnded(m.Ended)
		t.dirty = true
		if all {
			return true, nil
		}
		if err := t.syncSize(c); err != nil {
			return false, err
		}
	case protocol.TypeOpen:
		t.applyOpen(m)
		t.dirty = true
		if err := t.syncSize(c); err != nil {
			return false, err
		}
	case protocol.TypeDetach:
		all := t.detachPane(m.Current)
		if all {
			return true, nil
		}
		if err := t.syncSize(c); err != nil {
			return false, err
		}
	}
	return false, nil
}

func (t *tui) hasName(name string) bool {
	return t.root.contains(name)
}

// detachPane removes only the requested pane. The attach screen remains alive
// while other sessions are still visible.
func (t *tui) detachPane(name string) bool {
	if name == "" || t.root == nil || !t.root.contains(name) {
		return t.root == nil || t.root.leafCount() == 0
	}
	names := t.root.leafNames()
	oldIdx := 0
	for i, n := range names {
		if n == t.focus {
			oldIdx = i
			break
		}
	}
	t.cancelResize()
	t.root, _ = removeLeaf(t.root, name)
	delete(t.snapshots, name)
	delete(t.sentSizes, name)
	if t.root == nil || t.root.leafCount() == 0 {
		t.focus = ""
		return true
	}
	names = t.root.leafNames()
	if t.root.contains(t.focus) {
		return false
	}
	if oldIdx >= len(names) {
		oldIdx = len(names) - 1
	}
	if oldIdx < 0 {
		oldIdx = 0
	}
	t.focus = names[oldIdx]
	t.dirty = true
	return false
}

// applyEnded removes ended panes while preserving the focused pane when it
// still exists. It reports whether no panes remain.
func (t *tui) applyEnded(ended []string) bool {
	if t.root == nil {
		return true
	}
	oldFocus := t.focus
	oldNames := t.root.leafNames()
	oldIdx := -1
	for i, name := range oldNames {
		if name == oldFocus {
			oldIdx = i
			break
		}
	}
	removed := false
	for _, name := range ended {
		if t.root == nil || !t.root.contains(name) {
			continue
		}
		t.clearSelection()
		t.cancelResize()
		t.root, _ = removeLeaf(t.root, name)
		delete(t.snapshots, name)
		delete(t.sentSizes, name)
		t.ended = append(t.ended, name)
		removed = true
	}
	if !removed {
		return t.root == nil || t.root.leafCount() == 0
	}
	if t.root == nil || t.root.leafCount() == 0 {
		t.root = nil
		t.focus = ""
		return true
	}
	if oldFocus != "" && t.root.contains(oldFocus) {
		t.focus = oldFocus
		return false
	}
	newNames := t.root.leafNames()
	if oldIdx < 0 {
		oldIdx = 0
	}
	if oldIdx >= len(newNames) {
		oldIdx = len(newNames) - 1
	}
	if oldIdx < 0 {
		oldIdx = 0
	}
	t.focus = newNames[oldIdx]
	return false
}

// cycleFocus moves focus to the next pane in visual order.
func (t *tui) cycleFocus() {
	names := t.root.leafNames()
	if len(names) == 0 {
		t.focus = ""
		return
	}
	idx := -1
	for i, name := range names {
		if name == t.focus {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.focus = names[0]
		return
	}
	t.focus = names[(idx+1)%len(names)]
}

// applyOpen handles a nested trm attach. The focused pane is replaced by the
// requested sessions, split in the requested direction when there are several
// targets. The first target receives focus. If a target is already shown in
// another pane, that old pane is removed so a session is never displayed twice
// in one client.
func (t *tui) applyOpen(m *protocol.Message) {
	if t.root == nil {
		return
	}
	dir := SplitVertical
	switch m.Split {
	case protocol.SplitHorizontal:
		dir = SplitHorizontal
	case protocol.SplitVertical:
		dir = SplitVertical
	}

	targets := make([]string, 0, len(m.OpenNames))
	seen := make(map[string]bool, len(m.OpenNames))
	for _, name := range m.OpenNames {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		targets = append(targets, name)
	}
	if len(targets) == 0 {
		return
	}

	focus := t.focus
	if focus == "" || !t.root.contains(focus) {
		names := t.root.leafNames()
		if len(names) == 0 {
			return
		}
		focus = names[0]
	}

	// Remove old panes showing any target (except the pane being replaced) so
	// the same session never appears twice in this client.
	for _, name := range targets {
		if name == focus {
			continue
		}
		if t.root.contains(name) {
			t.root, _ = removeLeaf(t.root, name)
		}
	}

	next, ok := replaceLeaf(t.root, focus, dir, targets)
	if !ok {
		return
	}
	t.clearSelection()
	t.cancelResize()
	t.root = next
	t.focus = targets[0]

	// Keep snapshot state for targets that moved between panes; drop it only
	// for sessions that are no longer displayed.
	for name := range t.snapshots {
		if !t.root.contains(name) {
			delete(t.snapshots, name)
		}
	}
	t.dirty = true
}

func (t *tui) resize(width, height int, c *client.Client) error {
	if width <= 0 || height <= 0 || (width == t.width && height == t.height) {
		return nil
	}
	t.clearSelection()
	t.cancelResize()
	t.width, t.height = width, height
	t.dirty = true
	return t.syncSize(c)
}

// syncSize sends the current pane content sizes to the daemon when they
// changed. Too-small layouts leave the previous sizes in place.
func (t *tui) syncSize(c *client.Client) error {
	if t.root == nil || t.root.leafCount() == 0 {
		return nil
	}
	l := layoutTree(t.root, t.width, t.height)
	if !l.ok {
		return nil
	}
	views := make([]protocol.View, 0, len(l.panes))
	changed := len(t.sentSizes) != len(l.panes)
	for _, p := range l.panes {
		cols, rows := clampSize(p.content.w, p.content.h)
		views = append(views, protocol.View{Name: p.name, Cols: cols, Rows: rows})
		if s, ok := t.sentSizes[p.name]; !ok || s.cols != cols || s.rows != rows {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := c.Send(&protocol.Message{Type: protocol.TypeResize, Views: views}); err != nil {
		return err
	}
	t.sentSizes = make(map[string]sizePair, len(views))
	for _, v := range views {
		t.sentSizes[v.Name] = sizePair{cols: v.Cols, rows: v.Rows}
	}
	return nil
}

func isDetachKey(k uv.Key) bool {
	return k.Mod&uv.ModCtrl != 0 && k.Code == '\\'
}

func isNextPaneKey(k uv.Key) bool {
	return k.Mod&uv.ModCtrl != 0 && k.Code == ']'
}

func terminalSize() (int, int) {
	for _, f := range []*os.File{os.Stdout, os.Stdin, os.Stderr} {
		if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
			return w, h
		}
	}
	return 0, 0
}

func clampSize(cols, rows int) (int, int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if cols > 1000 {
		cols = 1000
	}
	if rows > 500 {
		rows = 500
	}
	return cols, rows
}
