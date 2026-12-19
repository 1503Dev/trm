// Package protocol defines the messages exchanged between the trm client and
// the background daemon.
package protocol

import (
	"bufio"
	"encoding/gob"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Message types. The Type field identifies the kind of a message. Requests
// and their responses use TypeRequest and TypeResponse; an attach connection
// switches to TypeAttach and then exchanges TypeInput, TypeResize, TypeScreen,
// TypeEnded, TypeOpen and TypeDetach messages.
const (
	TypeRequest  = "request"
	TypeResponse = "response"
	TypeAttach   = "attach"
	TypeAttached = "attached"
	TypeInput    = "input"
	TypeResize   = "resize"
	TypeDetach   = "detach"
	TypeScreen   = "screen"
	TypeEnded    = "ended"
	TypeOpen     = "open"
)

// Operations carried by TypeRequest messages.
const (
	OpPing      = "ping"
	OpNew       = "new"
	OpList      = "list"
	OpTerminate = "terminate"
	// OpOpen asks the client attached to the current session to replace its
	// focused pane with the named sessions. It is used when trm attach runs
	// inside a trm session.
	OpOpen = "open"
	// OpDetach asks the parent attachment to leave the current session view.
	OpDetach = "detach"
)

// Split directions carried by OpOpen requests and TypeOpen notifications.
// The empty value means the receiver chooses its default (vertical).
const (
	SplitDefault    = ""
	SplitHorizontal = "h"
	SplitVertical   = "v"
)

// Error codes used in responses. The daemon never sends localized text; the
// client translates these codes, so clients in different languages can share
// one daemon.
const (
	ErrSessionNotFound = "session_not_found"
	ErrSessionExists   = "session_exists"
	ErrInvalidName     = "invalid_name"
	ErrInvalidViews    = "invalid_views"
	ErrSpawnFailed     = "spawn_failed"
	ErrUnauthorized    = "unauthorized"
	ErrInternal        = "internal"
	ErrShuttingDown    = "shutting_down"
	ErrNoParent        = "no_parent"
)

// Color encoding for snapshot cells. Default means "use the outer terminal's
// default color". Basic is an ANSI 0-15 color, Indexed an ANSI 0-255 color and
// RGB a 24-bit color packed into V as 0xRRGGBB.
const (
	ColorDefault uint8 = iota
	ColorBasic
	ColorIndexed
	ColorRGB
)

// Message is the single, union-style wire message used in both directions.
// Only the fields relevant to Type/Op are populated.
type Message struct {
	Type string
	Op   string

	Token string

	OK        bool
	ErrCode   string
	ErrDetail string

	// New session request.
	Name    string
	Command string
	Dir     string
	Env     []string
	Cols    int
	Rows    int

	// Attach request and resize messages.
	Views []View

	// List response, and the Name of a newly created session.
	Sessions []SessionInfo

	// Attach stream.
	Snapshots []Snapshot
	Ended     []string
	Input     *Input

	// Nested attach: Current is the session a command is running in,
	// OpenNames are the sessions that replace the focused pane in its parent
	// trm, and Split is one of SplitDefault, SplitHorizontal or SplitVertical.
	Current   string
	OpenNames []string
	Split     string
}

// View is the size a client wants for one session on an attach connection.
type View struct {
	Name string
	Cols int
	Rows int
}

// SessionInfo is the public description of a session returned by list.
type SessionInfo struct {
	Name     string
	Command  string
	Cols     int
	Rows     int
	Attached int
	Created  time.Time
	PID      int
}

// KeyEvent is a keyboard event forwarded from the outer terminal to the
// session's terminal emulator, which encodes it using the session's modes.
type KeyEvent struct {
	Code int32
	Text string
	Mod  int
}

// MouseMode is the mouse-event granularity requested by the application in a
// session. It mirrors the common DEC mouse tracking modes.
type MouseMode uint8

// Mouse tracking modes.
const (
	MouseModeNone   MouseMode = iota
	MouseModePress            // press only
	MouseModeClick            // press and release
	MouseModeDrag             // press, release and drag
	MouseModeMotion           // all motion
)

// MouseEvent is a mouse or touch event forwarded to a session. Action is one
// of "click", "release", "wheel" or "motion". X and Y are zero-based cell
// coordinates relative to the session's own screen.
type MouseEvent struct {
	Action string
	X      int
	Y      int
	Button int
	Mod    int
}

// Input is a keyboard, paste or mouse event sent to the focused session.
type Input struct {
	Kind  string // "key", "text", "paste" or "mouse"
	Key   KeyEvent
	Text  string
	Mouse MouseEvent
}

// Color is a serializable terminal color.
type Color struct {
	Kind uint8
	V    uint32
}

// Cell is one terminal cell in a snapshot.
type Cell struct {
	Content   string
	Width     uint8
	Attrs     uint8
	Underline uint8
	Fg        Color
	Bg        Color
	ULColor   Color
}

// Snapshot is a full image of one session's visible terminal screen.
type Snapshot struct {
	Name          string
	Cols          int
	Rows          int
	Cells         []Cell
	CursorX       int
	CursorY       int
	CursorVisible bool
	CursorStyle   uint8
	CursorBlink   bool
	MouseMode     MouseMode
	Version       uint64
}

// ValidName reports whether name is a usable session name. Names may not be
// empty, start with '-', or contain whitespace or control characters.
func ValidName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Conn wraps the gob stream over a connection. Send is safe for concurrent
// use; a connection has exactly one reader. The gob type information for
// Message is sent once per connection and the connection stays open for the
// lifetime of the daemon or attach session.
type Conn struct {
	rwc net.Conn
	r   *bufio.Reader
	w   *bufio.Writer
	enc *gob.Encoder
	dec *gob.Decoder
	mu  sync.Mutex
}

// NewConn returns a wire connection over rwc.
func NewConn(rwc net.Conn) *Conn {
	r := bufio.NewReader(rwc)
	w := bufio.NewWriter(rwc)
	return &Conn{
		rwc: rwc,
		r:   r,
		w:   w,
		enc: gob.NewEncoder(w),
		dec: gob.NewDecoder(r),
	}
}

// Send encodes and flushes one message.
func (c *Conn) Send(m *Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.enc.Encode(m); err != nil {
		return err
	}
	return c.w.Flush()
}

// Recv decodes one message.
func (c *Conn) Recv(m *Message) error {
	return c.dec.Decode(m)
}

// Close closes the underlying connection.
func (c *Conn) Close() error {
	return c.rwc.Close()
}

// SetDeadline sets both the read and write deadline.
func (c *Conn) SetDeadline(t time.Time) error {
	return c.rwc.SetDeadline(t)
}

// SetReadDeadline sets the read deadline.
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.rwc.SetReadDeadline(t)
}

// SetWriteDeadline sets the write deadline.
func (c *Conn) SetWriteDeadline(t time.Time) error {
	return c.rwc.SetWriteDeadline(t)
}
