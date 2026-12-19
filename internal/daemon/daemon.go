// Package daemon implements the background trm server that owns sessions.
package daemon

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofrs/flock"

	"1503dev/trm/internal/protocol"
	"1503dev/trm/internal/state"
)

const (
	idleGrace        = 2 * time.Second
	snapshotInterval = 50 * time.Millisecond
)

// Server owns all sessions and accepts client connections on a loopback TCP
// port.
type Server struct {
	home        string
	token       string
	ln          net.Listener
	mu          sync.Mutex
	sessions    map[string]*Session
	attachments map[uint64]*attachment
	closing     bool
	idleTimer   *time.Timer

	nextSessionID    atomic.Uint64
	nextAttachmentID atomic.Uint64

	shutdownOnce sync.Once
	shutdownCh   chan struct{}
}

// Run starts the daemon and blocks until it exits. A per-user lifetime lock
// guarantees that only one daemon runs for a state directory.
func Run() error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	if err := state.Prepare(dir); err != nil {
		return err
	}

	lock := flock.New(filepath.Join(dir, state.DaemonLock))
	ok, err := lock.TryLock()
	if err != nil {
		return fmt.Errorf("locking daemon file: %w", err)
	}
	if !ok {
		// Another daemon is already running; this one has nothing to do.
		return nil
	}
	defer lock.Unlock()

	token, err := newToken()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s := &Server{
		home:        dir,
		token:       token,
		ln:          ln,
		sessions:    make(map[string]*Session),
		attachments: make(map[uint64]*attachment),
		shutdownCh:  make(chan struct{}),
	}
	st := &state.State{
		Addr:    ln.Addr().String(),
		Token:   token,
		PID:     os.Getpid(),
		Started: time.Now().Unix(),
	}
	if err := state.Write(dir, st); err != nil {
		_ = ln.Close()
		return err
	}

	// If the client that started us never creates a session, clean up after a
	// short idle period.
	s.armIdle()
	go s.acceptLoop()

	<-s.shutdownCh
	_ = ln.Close()

	s.mu.Lock()
	left := make([]*Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		left = append(left, sess)
	}
	s.sessions = make(map[string]*Session)
	s.mu.Unlock()
	for _, sess := range left {
		sess.Terminate()
	}

	_ = state.RemoveIfToken(dir, token)
	return nil
}

func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			select {
			case <-s.shutdownCh:
				return
			default:
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			log.Printf("accept: %v", err)
			return
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		go s.handleConn(conn)
	}
}

func (s *Server) authorized(token string) bool {
	if len(token) != len(s.token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}

func (s *Server) handleConn(nc net.Conn) {
	c := protocol.NewConn(nc)
	defer c.Close()

	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	var first protocol.Message
	if err := c.Recv(&first); err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})

	if !s.authorized(first.Token) {
		resp := protocol.Message{OK: false, ErrCode: protocol.ErrUnauthorized}
		if first.Type == protocol.TypeAttach {
			resp.Type = protocol.TypeAttached
		} else {
			resp.Type = protocol.TypeResponse
		}
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = c.Send(&resp)
		return
	}

	switch first.Type {
	case protocol.TypeRequest:
		_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		s.handleRequest(c, &first)
	case protocol.TypeAttach:
		s.handleAttach(c, &first)
	default:
		resp := protocol.Message{
			Type:      protocol.TypeResponse,
			OK:        false,
			ErrCode:   protocol.ErrInternal,
			ErrDetail: "unknown message type",
		}
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = c.Send(&resp)
	}
}

func (s *Server) handleRequest(c *protocol.Conn, m *protocol.Message) {
	var resp protocol.Message
	resp.Type = protocol.TypeResponse

	switch m.Op {
	case protocol.OpPing:
		resp.OK = true
	case protocol.OpList:
		resp = s.handleList()
	case protocol.OpNew:
		resp = s.handleNew(m)
	case protocol.OpTerminate:
		resp = s.handleTerminate(m)
	case protocol.OpOpen:
		resp = s.handleOpen(m)
	case protocol.OpDetach:
		resp = s.handleDetach(m)
	default:
		resp.ErrCode = protocol.ErrInternal
		resp.ErrDetail = "unknown operation"
	}

	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := c.Send(&resp); err != nil {
		log.Printf("send response: %v", err)
	}
}

func (s *Server) handleList() protocol.Message {
	resp := protocol.Message{Type: protocol.TypeResponse, OK: true}
	s.mu.Lock()
	infos := make([]protocol.SessionInfo, 0, len(s.sessions))
	for _, sess := range s.sessions {
		infos = append(infos, sess.Info())
	}
	s.mu.Unlock()
	sort.Slice(infos, func(i, j int) bool {
		return sessionNameLess(infos[i].Name, infos[j].Name)
	})
	resp.Sessions = infos
	return resp
}

func (s *Server) handleNew(m *protocol.Message) protocol.Message {
	resp := protocol.Message{Type: protocol.TypeResponse}
	cols, rows := m.Cols, m.Rows
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	if cols > 1000 {
		cols = 1000
	}
	if rows > 500 {
		rows = 500
	}

	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrShuttingDown
		return resp
	}
	name := m.Name
	if name == "" {
		name = s.generateNameLocked()
	} else {
		if !protocol.ValidName(name) {
			s.mu.Unlock()
			resp.ErrCode = protocol.ErrInvalidName
			resp.ErrDetail = name
			return resp
		}
		if _, exists := s.sessions[name]; exists {
			s.mu.Unlock()
			resp.ErrCode = protocol.ErrSessionExists
			resp.ErrDetail = name
			return resp
		}
	}

	sess, err := createSession(s.nextSessionID.Add(1), name, m.Command, m.Dir, m.Env, cols, rows)
	if err != nil {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrSpawnFailed
		resp.ErrDetail = err.Error()
		return resp
	}
	s.sessions[name] = sess
	s.stopIdleLocked()
	s.mu.Unlock()

	sess.startWait(s.sessionExited)
	resp.OK = true
	resp.Name = name
	return resp
}

func (s *Server) generateNameLocked() string {
	for i := 0; ; i++ {
		name := strconv.Itoa(i)
		if _, exists := s.sessions[name]; !exists {
			return name
		}
	}
}

func (s *Server) handleTerminate(m *protocol.Message) protocol.Message {
	resp := protocol.Message{Type: protocol.TypeResponse}
	if !protocol.ValidName(m.Name) {
		resp.ErrCode = protocol.ErrInvalidName
		resp.ErrDetail = m.Name
		return resp
	}

	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrShuttingDown
		return resp
	}
	sess, ok := s.sessions[m.Name]
	if !ok {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrSessionNotFound
		resp.ErrDetail = m.Name
		return resp
	}
	delete(s.sessions, m.Name)
	s.mu.Unlock()

	sess.Terminate()
	resp.OK = true
	return resp
}

// handleDetach asks the parent attachment displaying the current session to
// leave that pane without terminating the session.
func (s *Server) handleDetach(m *protocol.Message) protocol.Message {
	resp := protocol.Message{Type: protocol.TypeResponse}
	if !protocol.ValidName(m.Current) {
		resp.ErrCode = protocol.ErrSessionNotFound
		resp.ErrDetail = m.Current
		return resp
	}
	s.mu.Lock()
	current, ok := s.sessions[m.Current]
	if !ok {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrSessionNotFound
		resp.ErrDetail = m.Current
		return resp
	}
	currentID, lastInput := current.id, current.LastInput()
	candidates := make([]*attachment, 0, len(s.attachments))
	for _, a := range s.attachments {
		a.mu.Lock()
		id, viewed := a.views[m.Current]
		a.mu.Unlock()
		if viewed && id == currentID {
			candidates = append(candidates, a)
		}
	}
	s.mu.Unlock()
	// The attachment that most recently received input from this session is
	// the parent in which `trm d` is running.
	if lastInput != 0 {
		for i, a := range candidates {
			if a.id == lastInput {
				candidates[0], candidates[i] = candidates[i], candidates[0]
				break
			}
		}
	}
	for _, a := range candidates {
		if err := a.conn.Send(&protocol.Message{Type: protocol.TypeDetach, Current: m.Current}); err == nil {
			resp.OK = true
			return resp
		}
	}
	resp.ErrCode = protocol.ErrNoParent
	resp.ErrDetail = m.Current
	return resp
}

// handleOpen asks the trm client currently displaying the current session to
// replace its focused pane with the named sessions. It is used when trm
// attach runs inside a trm session instead of starting a nested TUI.
func (s *Server) handleOpen(m *protocol.Message) protocol.Message {
	resp := protocol.Message{Type: protocol.TypeResponse}
	if m.Split != protocol.SplitDefault && m.Split != protocol.SplitHorizontal && m.Split != protocol.SplitVertical {
		resp.ErrCode = protocol.ErrInternal
		resp.ErrDetail = "invalid split direction"
		return resp
	}
	if !protocol.ValidName(m.Current) {
		resp.ErrCode = protocol.ErrSessionNotFound
		resp.ErrDetail = m.Current
		return resp
	}
	if len(m.OpenNames) == 0 || len(m.OpenNames) > 64 {
		resp.ErrCode = protocol.ErrInvalidViews
		return resp
	}
	names := make([]string, 0, len(m.OpenNames))
	seen := make(map[string]bool, len(m.OpenNames))
	for _, name := range m.OpenNames {
		if !protocol.ValidName(name) {
			resp.ErrCode = protocol.ErrInvalidName
			resp.ErrDetail = name
			return resp
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrShuttingDown
		return resp
	}
	current, ok := s.sessions[m.Current]
	if !ok {
		s.mu.Unlock()
		resp.ErrCode = protocol.ErrSessionNotFound
		resp.ErrDetail = m.Current
		return resp
	}
	for _, name := range names {
		if _, ok := s.sessions[name]; !ok {
			s.mu.Unlock()
			resp.ErrCode = protocol.ErrSessionNotFound
			resp.ErrDetail = name
			return resp
		}
	}
	currentID := current.id
	lastInput := current.LastInput()
	atts := make([]*attachment, 0, len(s.attachments))
	for _, a := range s.attachments {
		atts = append(atts, a)
	}
	s.mu.Unlock()

	candidates := make([]*attachment, 0, len(atts))
	for _, a := range atts {
		a.mu.Lock()
		id, ok := a.views[m.Current]
		a.mu.Unlock()
		if ok && id == currentID {
			candidates = append(candidates, a)
		}
	}
	if len(candidates) == 0 {
		resp.ErrCode = protocol.ErrNoParent
		resp.ErrDetail = m.Current
		return resp
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].id > candidates[j].id
	})
	if lastInput != 0 {
		for i, a := range candidates {
			if a.id == lastInput {
				candidates[0], candidates[i] = candidates[i], candidates[0]
				break
			}
		}
	}

	msg := &protocol.Message{
		Type:      protocol.TypeOpen,
		Current:   m.Current,
		OpenNames: names,
		Split:     m.Split,
	}
	for _, a := range candidates {
		if err := a.conn.Send(msg); err == nil {
			resp.OK = true
			return resp
		}
	}
	resp.ErrCode = protocol.ErrNoParent
	resp.ErrDetail = m.Current
	return resp
}

func (s *Server) sessionExited(sess *Session, err error) {
	if err != nil {
		log.Printf("session %q exited: %v", sess.name, err)
	}
	s.mu.Lock()
	if cur, ok := s.sessions[sess.name]; ok && cur == sess {
		delete(s.sessions, sess.name)
	}
	s.mu.Unlock()
	s.armIdle()
}

func (s *Server) armIdle() {
	s.mu.Lock()
	if s.closing || len(s.sessions) != 0 {
		s.mu.Unlock()
		return
	}
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	s.idleTimer = time.AfterFunc(idleGrace, s.idleExpired)
	s.mu.Unlock()
}

func (s *Server) stopIdleLocked() {
	if s.idleTimer != nil {
		s.idleTimer.Stop()
		s.idleTimer = nil
	}
}

func (s *Server) idleExpired() {
	s.mu.Lock()
	if s.closing || len(s.sessions) != 0 {
		s.idleTimer = nil
		s.mu.Unlock()
		return
	}
	s.idleTimer = nil
	s.closing = true
	s.mu.Unlock()
	s.shutdownNow()
}

func (s *Server) shutdownNow() {
	s.shutdownOnce.Do(func() {
		s.mu.Lock()
		s.closing = true
		if s.idleTimer != nil {
			s.idleTimer.Stop()
			s.idleTimer = nil
		}
		s.mu.Unlock()
		if s.ln != nil {
			_ = s.ln.Close()
		}
		close(s.shutdownCh)
	})
}

func sessionNameLess(a, b string) bool {
	ai, aerr := strconv.Atoi(a)
	bi, berr := strconv.Atoi(b)
	switch {
	case aerr == nil && berr == nil:
		return ai < bi
	case aerr == nil:
		return true
	case berr == nil:
		return false
	default:
		return a < b
	}
}
