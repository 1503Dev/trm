// Package client contains the client side of the daemon connection: opening
// connections, one-shot requests, and auto-starting the daemon.
package client

import (
	"errors"
	"fmt"
	"net"
	"time"

	"1503dev/trm/internal/protocol"
	"1503dev/trm/internal/state"
)

// ErrNoDaemon means that there is no reachable trm daemon. Operations that
// need an existing session treat this like "session not found"; list treats
// it as an empty session list.
var ErrNoDaemon = errors.New("trm daemon is not running")

// Client is one authenticated connection to the daemon.
type Client struct {
	conn  *protocol.Conn
	token string
}

// Open connects to an already running daemon. It does not start one.
func Open() (*Client, error) {
	dir, err := state.Dir()
	if err != nil {
		return nil, err
	}
	st, err := state.Read(dir)
	if err != nil {
		return nil, ErrNoDaemon
	}
	rwc, err := net.DialTimeout("tcp", st.Addr, 2*time.Second)
	if err != nil {
		return nil, ErrNoDaemon
	}
	if tcp, ok := rwc.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
	return &Client{conn: protocol.NewConn(rwc), token: st.Token}, nil
}

// Send attaches the authentication token and sends a message.
func (c *Client) Send(m *protocol.Message) error {
	m.Token = c.token
	return c.conn.Send(m)
}

// Recv reads one message.
func (c *Client) Recv() (*protocol.Message, error) {
	var m protocol.Message
	if err := c.conn.Recv(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Close closes the connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// SetReadDeadline sets the read deadline on the underlying connection.
func (c *Client) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

// SetDeadline sets both deadlines on the underlying connection.
func (c *Client) SetDeadline(t time.Time) error {
	return c.conn.SetDeadline(t)
}

// Request performs a one-shot request over a fresh connection. The daemon
// closes the connection after sending the response.
func Request(m *protocol.Message) (*protocol.Message, error) {
	c, err := Open()
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return nil, err
	}
	if err := c.Send(m); err != nil {
		return nil, err
	}
	return c.Recv()
}

// ping reports whether a reachable, authenticated daemon is running.
func ping() error {
	c, err := Open()
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if err := c.Send(&protocol.Message{Type: protocol.TypeRequest, Op: protocol.OpPing}); err != nil {
		return err
	}
	resp, err := c.Recv()
	if err != nil {
		return err
	}
	if !resp.OK {
		return fmt.Errorf("ping failed: %s", resp.ErrCode)
	}
	return nil
}
