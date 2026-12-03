package control

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
)

// ErrNotInInterm means INTERM_PIPE is unset: the caller doesn't run inside an InTerm pill.
var ErrNotInInterm = errors.New("not running inside InTerm (INTERM_PIPE is not set)")

// Client is a minimal JSON-RPC 2.0 client for the control pipe (used by intermctl and tests).
type Client struct {
	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Scanner
	next int64
}

// DialEnv connects to the InTerm instance named by INTERM_PIPE.
func DialEnv(timeout time.Duration) (*Client, error) {
	pipe := os.Getenv("INTERM_PIPE")
	if pipe == "" {
		return nil, ErrNotInInterm
	}
	return Dial(pipe, timeout)
}

// Dial connects to a control pipe.
func Dial(pipe string, timeout time.Duration) (*Client, error) {
	c, err := winio.DialPipe(pipe, &timeout)
	if err != nil {
		return nil, fmt.Errorf("InTerm is not reachable at %s: %w", pipe, err)
	}
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 64<<10), maxLineBytes)
	return &Client{conn: c, rd: sc}, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Call sends one request and decodes the result into out (if non-nil). Server errors come back as *Error.
func (c *Client) Call(method string, params, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	id := c.next
	req := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := c.conn.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	for {
		if !c.rd.Scan() {
			if err := c.rd.Err(); err != nil {
				return fmt.Errorf("receive: %w", err)
			}
			return errors.New("receive: InTerm closed the connection")
		}
		var resp struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *Error          `json:"error"`
		}
		if err := json.Unmarshal(c.rd.Bytes(), &resp); err != nil {
			return fmt.Errorf("receive: %w", err)
		}
		if string(resp.ID) != fmt.Sprint(id) && string(resp.ID) != "null" {
			continue // not ours (should not happen: one request at a time)
		}
		if resp.Error != nil {
			return resp.Error
		}
		if out != nil && len(resp.Result) > 0 {
			return json.Unmarshal(resp.Result, out)
		}
		return nil
	}
}
