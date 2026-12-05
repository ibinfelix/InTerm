// Package control implements the FR-22 Agent Control Interface (S12, BL-006): a Windows named pipe that
// speaks line-delimited JSON-RPC 2.0, lets processes running inside InTerm pills list, search, read and wait
// on pills, start pills they own, and type into, kill or restart only those (decision D4).
package control

import (
	"encoding/json"
	"fmt"
)

// Method names (FR-22 operations).
const (
	MethodList    = "list"
	MethodStatus  = "status"
	MethodSearch  = "search"
	MethodOutput  = "output"
	MethodWait    = "wait"
	MethodRun     = "run"
	MethodInput   = "input"
	MethodKill    = "kill"
	MethodRestart = "restart"
	MethodAttend  = "attention"
)

// JSON-RPC 2.0 error codes. -327xx are the standard ones; -320xx are InTerm's.
const (
	CodeParseError       = -32700
	CodeInvalidRequest   = -32600
	CodeMethodNotFound   = -32601
	CodeInvalidParams    = -32602
	CodeInternal         = -32603
	CodePermissionDenied = -32001
	CodeNotFound         = -32002
	CodeCollision        = -32003
	CodeTimeout          = -32004
)

// maxLineBytes bounds one request or response line.
const maxLineBytes = 4 << 20

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is a JSON-RPC error object; it is also the error type Client.Call returns for server errors.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func newError(code int, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Request parameter shapes.

// IDParams addresses one pill.
type IDParams struct {
	ID string `json:"id"`
}

// OutputParams asks for a pill's ANSI-stripped output tail.
type OutputParams struct {
	ID    string `json:"id"`
	Lines int    `json:"lines,omitempty"`
}

// WaitParams blocks until a pill exits, reports a port, or prints a pattern.
type WaitParams struct {
	ID        string `json:"id"`
	Until     string `json:"until"` // exit | port | pattern
	Pattern   string `json:"pattern,omitempty"`
	TimeoutMs int    `json:"timeoutMs,omitempty"`
}

// RunParams starts a pill owned by the caller.
type RunParams struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd,omitempty"`
	Label   string `json:"label,omitempty"`
}

// InputParams types text into a pill the caller owns.
type InputParams struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// AttentionParams marks (or with Clear, clears) the caller's own pill as awaiting a decision (FR-6).
type AttentionParams struct {
	Clear  bool   `json:"clear,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Wait conditions.
const (
	UntilExit    = "exit"
	UntilPort    = "port"
	UntilPattern = "pattern"
)

// Wait timeouts.
const (
	DefaultWaitMs = 30_000
	MaxWaitMs     = 600_000
)
