package daemon

import (
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"charm.land/cvt"
	pty "github.com/aymanbagabas/go-pty"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"1503dev/trm/internal/protocol"
)

type viewSize struct {
	cols int
	rows int
}

// Session is one PTY-backed process and its terminal emulator. Output keeps
// being read into the emulator while no client is attached, so attaching
// later shows the current screen state.
type Session struct {
	id        uint64
	name      string
	command   string
	display   string
	dir       string
	shell     string
	createdAt time.Time
	pid       int

	pty pty.Pty
	cmd *pty.Cmd
	emu *cvt.SafeEmulator

	version atomic.Uint64
	// lastInput is the attachment id that most recently typed in this session.
	// It is used to choose which parent trm client to notify when trm attach
	// is run inside the session.
	lastInput atomic.Uint64

	// stateMu makes screen writes and snapshots atomic with respect to each
	// other, so a snapshot's cells, size and cursor always belong to the same
	// terminal state.
	stateMu sync.RWMutex

	viewMu  sync.Mutex
	viewers map[uint64]viewSize
	cols    int
	rows    int

	// mouseModes mirrors the mouse tracking modes enabled by the application
	// running in the PTY. cvt calls the callbacks while it processes output;
	// only atomic access is used from there.
	mouseModes atomic.Uint32

	closeOnce sync.Once
}

const (
	mouseBitPress uint32 = 1 << iota
	mouseBitClick
	mouseBitHighlight
	mouseBitDrag
	mouseBitMotion
	mouseBitSGR
)

// createSession starts command (or an interactive shell when command is
// empty) in a new PTY and creates its terminal emulator.
func createSession(id uint64, name, command, dir string, clientEnv []string, cols, rows int) (*Session, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	env := clientEnv
	if len(env) == 0 {
		env = os.Environ()
	}
	env = sessionEnv(env, name)

	shell, args := shellCommand(env, command)

	p, err := pty.New()
	if err != nil {
		return nil, err
	}
	if err := p.Resize(cols, rows); err != nil {
		_ = p.Close()
		return nil, err
	}
	cmd := p.Command(shell, args...)
	cmd.Env = env
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, err
	}

	display := command
	if display == "" {
		display = filepath.Base(shell)
	}
	s := &Session{
		id:        id,
		name:      name,
		command:   command,
		display:   display,
		dir:       dir,
		shell:     shell,
		createdAt: time.Now(),
		pty:       p,
		cmd:       cmd,
		emu:       cvt.NewSafeEmulator(cols, rows),
		viewers:   make(map[uint64]viewSize),
		cols:      cols,
		rows:      rows,
	}
	if cmd.Process != nil {
		s.pid = cmd.Process.Pid
	}
	s.watchMouseModes()

	go s.pumpOutput()
	go s.pumpInput()
	return s, nil
}

// watchMouseModes keeps Session.MouseMode up to date with the modes the
// application sets in its terminal. The callbacks are invoked by cvt while it
// parses output, so they must not lock Session.stateMu.
func (s *Session) watchMouseModes() {
	s.emu.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(mode ansi.Mode) { s.setMouseMode(mode, true) },
		DisableMode: func(mode ansi.Mode) { s.setMouseMode(mode, false) },
	})
}

func (s *Session) setMouseMode(mode ansi.Mode, enabled bool) {
	var bit uint32
	switch mode {
	case ansi.ModeMouseExtSgr:
		bit = mouseBitSGR
	case ansi.ModeMouseX10:
		bit = mouseBitPress
	case ansi.ModeMouseNormal:
		bit = mouseBitClick
	case ansi.ModeMouseHighlight:
		bit = mouseBitHighlight
	case ansi.ModeMouseButtonEvent:
		bit = mouseBitDrag
	case ansi.ModeMouseAnyEvent:
		bit = mouseBitMotion
	default:
		return
	}
	for {
		old := s.mouseModes.Load()
		next := old
		if enabled {
			next |= bit
		} else {
			next &^= bit
		}
		if s.mouseModes.CompareAndSwap(old, next) {
			return
		}
	}
}

// MouseMode returns the most permissive mouse tracking mode the application has
// enabled. cvt gives the later DEC modes priority, and any-event tracking
// subsumes the narrower modes.
func (s *Session) MouseMode() protocol.MouseMode {
	bits := s.mouseModes.Load()
	switch {
	case bits&mouseBitMotion != 0:
		return protocol.MouseModeMotion
	case bits&mouseBitDrag != 0:
		return protocol.MouseModeDrag
	case bits&(mouseBitClick|mouseBitHighlight) != 0:
		return protocol.MouseModeClick
	case bits&mouseBitPress != 0:
		return protocol.MouseModePress
	default:
		return protocol.MouseModeNone
	}
}

// pumpOutput moves PTY output into the emulator.
func (s *Session) pumpOutput() {
	buf := make([]byte, 32*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			s.stateMu.Lock()
			if _, werr := s.emu.Write(buf[:n]); werr == nil {
				s.version.Add(1)
			}
			s.stateMu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

// pumpInput moves input encoded by the emulator (keys, pastes and terminal
// query replies) into the PTY.
func (s *Session) pumpInput() {
	buf := make([]byte, 32*1024)
	for {
		n, err := s.emu.Read(buf)
		if n > 0 {
			if _, werr := s.pty.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// startWait waits for the session process. onExit is called after the process
// exits and before the PTY is closed.
func (s *Session) startWait(onExit func(*Session, error)) {
	go func() {
		err := s.cmd.Wait()
		onExit(s, err)
		s.Close()
	}()
}

// Close closes the PTY and the emulator's input pipe. It is idempotent.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		// viewMu also serializes Resize/Close so a viewer update cannot resize a
		// PTY that is being closed concurrently.
		s.viewMu.Lock()
		defer s.viewMu.Unlock()
		if s.pty != nil {
			_ = s.pty.Close()
		}
		if s.emu != nil {
			_ = s.emu.Close()
		}
	})
}

// Terminate kills the session's process group and closes its resources.
func (s *Session) Terminate() {
	if s.pid > 0 {
		killProcessTree(s.pid)
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	s.Close()
}

// Version returns a counter that changes whenever the session's screen or
// size may have changed.
func (s *Session) Version() uint64 {
	return s.version.Load()
}

// TouchInput records the attachment that sent input to this session.
func (s *Session) TouchInput(id uint64) {
	s.lastInput.Store(id)
}

// LastInput returns the most recent input attachment id, or zero.
func (s *Session) LastInput() uint64 {
	return s.lastInput.Load()
}

// AddViewer registers an attachment with the desired content size. All
// viewers share the smallest requested size, like tmux clients sharing a
// window.
func (s *Session) AddViewer(id uint64, cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	s.viewMu.Lock()
	s.viewers[id] = viewSize{cols: cols, rows: rows}
	s.applySizeLocked()
	s.viewMu.Unlock()
}

// UpdateViewer updates the size an existing attachment wants.
func (s *Session) UpdateViewer(id uint64, cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	s.viewMu.Lock()
	if _, ok := s.viewers[id]; ok {
		s.viewers[id] = viewSize{cols: cols, rows: rows}
		s.applySizeLocked()
	}
	s.viewMu.Unlock()
}

// RemoveViewer removes an attachment. When the last viewer leaves, the
// current size is kept.
func (s *Session) RemoveViewer(id uint64) {
	s.viewMu.Lock()
	if _, ok := s.viewers[id]; ok {
		delete(s.viewers, id)
		s.applySizeLocked()
	}
	s.viewMu.Unlock()
}

// applySizeLocked applies the minimum size requested by all viewers.
func (s *Session) applySizeLocked() {
	minCols, minRows := 0, 0
	for _, v := range s.viewers {
		if v.cols <= 0 || v.rows <= 0 {
			continue
		}
		if minCols == 0 || v.cols < minCols {
			minCols = v.cols
		}
		if minRows == 0 || v.rows < minRows {
			minRows = v.rows
		}
	}
	if minCols == 0 || minRows == 0 {
		return
	}
	if minCols == s.cols && minRows == s.rows {
		return
	}
	s.cols = minCols
	s.rows = minRows
	s.stateMu.Lock()
	s.emu.Resize(minCols, minRows)
	_ = s.pty.Resize(minCols, minRows)
	s.version.Add(1)
	s.stateMu.Unlock()
}

// Info returns the data shown by trm list.
func (s *Session) Info() protocol.SessionInfo {
	s.viewMu.Lock()
	cols, rows, attached := s.cols, s.rows, len(s.viewers)
	s.viewMu.Unlock()
	return protocol.SessionInfo{
		Name:     s.name,
		Command:  s.display,
		Cols:     cols,
		Rows:     rows,
		Attached: attached,
		Created:  s.createdAt,
		PID:      s.pid,
	}
}

// SendKey encodes a key event with the session's current terminal modes and
// forwards it to the PTY.
func (s *Session) SendKey(k uv.Key) {
	s.emu.SendKey(uv.KeyPressEvent(k))
}

// SendText forwards raw text to the PTY.
func (s *Session) SendText(text string) {
	s.emu.SendText(text)
}

// Paste forwards pasted text, using bracketed paste when the application
// enabled it.
func (s *Session) Paste(text string) {
	s.emu.Paste(text)
}

// SendMouse encodes a mouse or touch event with the session's current mouse
// modes and forwards it to the PTY. cvt drops the event when the application
// has not enabled mouse tracking.
func (s *Session) SendMouse(m uv.MouseEvent) {
	mode := s.MouseMode()
	switch ev := m.(type) {
	case uv.MouseMotionEvent:
		if mode < protocol.MouseModeDrag || (ev.Button == uv.MouseNone && mode != protocol.MouseModeMotion) {
			return
		}
	case uv.MouseReleaseEvent:
		if mode < protocol.MouseModeClick {
			return
		}
		// Legacy mouse reports encode release as button 3. Only SGR
		// distinguishes press and release by the final M/m byte.
		if s.mouseModes.Load()&mouseBitSGR == 0 {
			ev.Button = uv.MouseNone
			m = ev
		}
	}
	s.emu.SendMouse(m)
}

// Snapshot captures the visible screen and cursor of the session.
func (s *Session) Snapshot() protocol.Snapshot {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()

	version := s.version.Load()
	w, h := s.emu.Width(), s.emu.Height()
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	cells := make([]protocol.Cell, 0, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := s.emu.CellAt(x, y)
			if c == nil {
				cells = append(cells, protocol.Cell{Content: " ", Width: 1})
				continue
			}
			cells = append(cells, cellToWire(c))
		}
	}
	pos := s.emu.CursorPosition()
	style, blink := s.emu.CursorStyle()
	return protocol.Snapshot{
		Name:          s.name,
		Cols:          w,
		Rows:          h,
		Cells:         cells,
		CursorX:       pos.X,
		CursorY:       pos.Y,
		CursorVisible: !s.emu.CursorHidden(),
		CursorStyle:   uint8(style),
		CursorBlink:   blink,
		MouseMode:     s.MouseMode(),
		Version:       version,
	}
}

func cellToWire(c *uv.Cell) protocol.Cell {
	width := c.Width
	if width < 0 {
		width = 0
	}
	if width > 255 {
		width = 255
	}
	return protocol.Cell{
		Content:   c.Content,
		Width:     uint8(width),
		Attrs:     c.Style.Attrs,
		Underline: uint8(c.Style.Underline),
		Fg:        colorToWire(c.Style.Fg),
		Bg:        colorToWire(c.Style.Bg),
		ULColor:   colorToWire(c.Style.UnderlineColor),
	}
}

func colorToWire(c color.Color) protocol.Color {
	switch v := c.(type) {
	case nil:
		return protocol.Color{Kind: protocol.ColorDefault}
	case ansi.BasicColor:
		return protocol.Color{Kind: protocol.ColorBasic, V: uint32(v)}
	case ansi.IndexedColor:
		return protocol.Color{Kind: protocol.ColorIndexed, V: uint32(v)}
	default:
		r, g, b, _ := c.RGBA()
		return protocol.Color{
			Kind: protocol.ColorRGB,
			V:    (r>>8)<<16 | (g>>8)<<8 | (b >> 8),
		}
	}
}

// sessionEnv returns a copy of base with the variables trm sets for a session.
func sessionEnv(base []string, name string) []string {
	env := append([]string(nil), base...)
	env = setEnvVar(env, "TERM", "xterm-256color")
	env = setEnvVar(env, "COLORTERM", "truecolor")
	env = setEnvVar(env, "TERM_PROGRAM", "trm")
	env = setEnvVar(env, "TRM_SESSION", name)
	return env
}

func setEnvVar(env []string, key, value string) []string {
	for i, entry := range env {
		k := entry
		if idx := strings.IndexByte(entry, '='); idx >= 0 {
			k = entry[:idx]
		}
		same := k == key
		if runtime.GOOS == "windows" {
			same = strings.EqualFold(k, key)
		}
		if same {
			env[i] = key + "=" + value
			return env
		}
	}
	return append(env, key+"="+value)
}

func envValue(env []string, key string) string {
	for _, entry := range env {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		same := k == key
		if runtime.GOOS == "windows" {
			same = strings.EqualFold(k, key)
		}
		if same {
			return v
		}
	}
	return ""
}

// shellCommand selects the user's shell and, when command is not empty, the
// arguments that make it run command and exit.
func shellCommand(env []string, command string) (string, []string) {
	shell := envValue(env, "TRM_SHELL")
	if shell == "" {
		shell = envValue(env, "SHELL")
	}
	if runtime.GOOS == "windows" {
		if shell == "" {
			shell = envValue(env, "COMSPEC")
		}
		if shell == "" {
			shell = "cmd.exe"
		}
		if command == "" {
			return shell, nil
		}
		switch strings.ToLower(filepath.Base(shell)) {
		case "cmd", "cmd.exe":
			return shell, []string{"/C", command}
		case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
			return shell, []string{"-NoLogo", "-Command", command}
		default:
			return shell, []string{"-c", command}
		}
	}
	if shell == "" {
		shell = "/bin/sh"
	}
	if command == "" {
		return shell, nil
	}
	return shell, []string{"-c", command}
}
