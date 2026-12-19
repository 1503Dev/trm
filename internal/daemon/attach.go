package daemon

import (
	"sync"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"1503dev/trm/internal/protocol"
)

// attachment is one client attached to one or more sessions.
type attachment struct {
	srv  *Server
	id   uint64
	conn *protocol.Conn

	mu       sync.Mutex
	views    map[string]uint64 // session name -> session id at attach time
	lastSent map[string]uint64

	done      chan struct{}
	closeOnce sync.Once
}

func clampViewSize(cols, rows int) (int, int) {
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

func (s *Server) handleAttach(c *protocol.Conn, first *protocol.Message) {
	views := first.Views
	if len(views) == 0 || len(views) > 64 {
		s.sendAttachError(c, protocol.ErrInvalidViews, "")
		return
	}
	seen := make(map[string]bool, len(views))
	for _, v := range views {
		if !protocol.ValidName(v.Name) || v.Cols <= 0 || v.Rows <= 0 || seen[v.Name] {
			s.sendAttachError(c, protocol.ErrInvalidViews, "")
			return
		}
		seen[v.Name] = true
	}

	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		s.sendAttachError(c, protocol.ErrShuttingDown, "")
		return
	}
	sessions := make([]*Session, len(views))
	for i, v := range views {
		sess, ok := s.sessions[v.Name]
		if !ok {
			s.mu.Unlock()
			s.sendAttachError(c, protocol.ErrSessionNotFound, v.Name)
			return
		}
		sessions[i] = sess
	}

	id := s.nextAttachmentID.Add(1)
	a := &attachment{
		srv:      s,
		id:       id,
		conn:     c,
		views:    make(map[string]uint64, len(views)),
		lastSent: make(map[string]uint64, len(views)),
		done:     make(chan struct{}),
	}
	for i, v := range views {
		sess := sessions[i]
		cols, rows := clampViewSize(v.Cols, v.Rows)
		sess.AddViewer(id, cols, rows)
		a.views[v.Name] = sess.id
	}
	s.mu.Unlock()

	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	ack := protocol.Message{Type: protocol.TypeAttached, OK: true}
	if err := c.Send(&ack); err != nil {
		a.close()
		return
	}
	_ = c.SetWriteDeadline(time.Time{})

	s.mu.Lock()
	s.attachments[a.id] = a
	s.mu.Unlock()

	go func() {
		a.writerLoop()
		a.close()
	}()
	a.readerLoop()
	a.close()
}

func (s *Server) sendAttachError(c *protocol.Conn, code, detail string) {
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = c.Send(&protocol.Message{
		Type:      protocol.TypeAttached,
		OK:        false,
		ErrCode:   code,
		ErrDetail: detail,
	})
}

func (s *Server) lookupSession(name string) *Session {
	s.mu.Lock()
	sess := s.sessions[name]
	s.mu.Unlock()
	return sess
}

// sessionFor returns the session attached under name, but only if it is still
// the exact session the client originally attached to.
func (a *attachment) sessionFor(name string) *Session {
	a.mu.Lock()
	id, ok := a.views[name]
	a.mu.Unlock()
	if !ok {
		return nil
	}
	sess := a.srv.lookupSession(name)
	if sess == nil || sess.id != id {
		return nil
	}
	return sess
}

func (a *attachment) readerLoop() {
	for {
		var m protocol.Message
		if err := a.conn.Recv(&m); err != nil {
			return
		}
		switch m.Type {
		case protocol.TypeInput:
			if m.Input == nil {
				continue
			}
			sess := a.sessionFor(m.Name)
			if sess == nil {
				continue
			}
			sess.TouchInput(a.id)
			switch m.Input.Kind {
			case "key":
				sess.SendKey(uv.Key{
					Code: rune(m.Input.Key.Code),
					Text: m.Input.Key.Text,
					Mod:  uv.KeyMod(m.Input.Key.Mod),
				})
			case "text":
				sess.SendText(m.Input.Text)
			case "paste":
				sess.Paste(m.Input.Text)
			case "mouse":
				if ev := wireMouseEvent(m.Input.Mouse); ev != nil {
					sess.SendMouse(ev)
				}
			}
		case protocol.TypeResize:
			// A resize message always carries the client's complete current
			// view set. Extra names add views, and names that disappeared
			// (for example after the focused pane was replaced) stop being
			// viewed by this attachment.
			a.syncViews(m.Views)
		case protocol.TypeDetach:
			return
		}
	}
}

func wireMouseEvent(in protocol.MouseEvent) uv.MouseEvent {
	m := uv.Mouse{
		X:      in.X,
		Y:      in.Y,
		Button: uv.MouseButton(in.Button),
		Mod:    uv.KeyMod(in.Mod),
	}
	switch in.Action {
	case "click":
		return uv.MouseClickEvent(m)
	case "release":
		return uv.MouseReleaseEvent(m)
	case "wheel":
		return uv.MouseWheelEvent(m)
	case "motion":
		return uv.MouseMotionEvent(m)
	default:
		return nil
	}
}

// syncViews reconciles this attachment's views with the client's complete view
// set.
func (a *attachment) syncViews(views []protocol.View) {
	desired := make(map[string]struct{}, len(views))
	for _, v := range views {
		if v.Cols <= 0 || v.Rows <= 0 {
			continue
		}
		desired[v.Name] = struct{}{}
		a.updateOrAddView(v)
	}

	type removedView struct {
		name string
		id   uint64
	}
	var removed []removedView
	a.mu.Lock()
	for name, id := range a.views {
		if _, ok := desired[name]; !ok {
			delete(a.views, name)
			delete(a.lastSent, name)
			removed = append(removed, removedView{name: name, id: id})
		}
	}
	a.mu.Unlock()
	for _, r := range removed {
		sess := a.srv.lookupSession(r.name)
		if sess != nil && sess.id == r.id {
			sess.RemoveViewer(a.id)
		}
	}
}

// updateOrAddView updates an existing view's size, or starts viewing a session
// that was added to the attachment (for example by open-in-parent).
func (a *attachment) updateOrAddView(v protocol.View) {
	cols, rows := clampViewSize(v.Cols, v.Rows)

	a.mu.Lock()
	id, exists := a.views[v.Name]
	a.mu.Unlock()
	if exists {
		sess := a.srv.lookupSession(v.Name)
		if sess != nil && sess.id == id {
			sess.UpdateViewer(a.id, cols, rows)
			return
		}
		a.mu.Lock()
		delete(a.views, v.Name)
		delete(a.lastSent, v.Name)
		a.mu.Unlock()
		_ = a.conn.Send(&protocol.Message{Type: protocol.TypeEnded, Ended: []string{v.Name}})
		return
	}

	sess := a.srv.lookupSession(v.Name)
	if sess == nil {
		_ = a.conn.Send(&protocol.Message{Type: protocol.TypeEnded, Ended: []string{v.Name}})
		return
	}
	sess.AddViewer(a.id, cols, rows)
	a.mu.Lock()
	a.views[v.Name] = sess.id
	delete(a.lastSent, v.Name)
	a.mu.Unlock()
}

func (a *attachment) writerLoop() {
	ticker := time.NewTicker(snapshotInterval)
	defer ticker.Stop()

	for {
		select {
		case <-a.done:
			return
		case <-ticker.C:
		}

		a.mu.Lock()
		views := make(map[string]uint64, len(a.views))
		for name, id := range a.views {
			views[name] = id
		}
		last := make(map[string]uint64, len(a.lastSent))
		for name, ver := range a.lastSent {
			last[name] = ver
		}
		a.mu.Unlock()

		var snaps []protocol.Snapshot
		var ended []string
		newLast := make(map[string]uint64)

		for name, id := range views {
			select {
			case <-a.done:
				return
			default:
			}
			sess := a.srv.lookupSession(name)
			if sess == nil || sess.id != id {
				ended = append(ended, name)
				continue
			}
			ver := sess.Version()
			prev, sent := last[name]
			if sent && prev == ver {
				continue
			}
			snap := sess.Snapshot()
			snaps = append(snaps, snap)
			newLast[name] = snap.Version
		}

		if len(ended) > 0 {
			a.mu.Lock()
			for _, name := range ended {
				delete(a.views, name)
				delete(a.lastSent, name)
			}
			empty := len(a.views) == 0
			a.mu.Unlock()
			if err := a.conn.Send(&protocol.Message{Type: protocol.TypeEnded, Ended: ended}); err != nil {
				return
			}
			if empty {
				return
			}
		}

		if len(snaps) > 0 {
			if err := a.conn.Send(&protocol.Message{Type: protocol.TypeScreen, Snapshots: snaps}); err != nil {
				return
			}
			a.mu.Lock()
			for name, ver := range newLast {
				if _, ok := a.views[name]; ok {
					a.lastSent[name] = ver
				}
			}
			a.mu.Unlock()
		}
	}
}

// close closes the connection and drops this attachment's views from every
// session it still belongs to.
func (a *attachment) close() {
	a.closeOnce.Do(func() {
		close(a.done)
		_ = a.conn.Close()
		a.srv.mu.Lock()
		delete(a.srv.attachments, a.id)
		a.srv.mu.Unlock()
		a.mu.Lock()
		views := make(map[string]uint64, len(a.views))
		for name, id := range a.views {
			views[name] = id
		}
		a.mu.Unlock()
		for name, id := range views {
			sess := a.srv.lookupSession(name)
			if sess != nil && sess.id == id {
				sess.RemoveViewer(a.id)
			}
		}
	})
}
