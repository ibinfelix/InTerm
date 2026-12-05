package control

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"interm/internal/dsa"
	"interm/internal/manager"
)

// Backend is what the control server needs from the Manager (*manager.Manager implements it).
type Backend interface {
	ListPills() []dsa.ProcessInfo
	PillStatus(id string) (dsa.ProcessInfo, bool)
	SearchPills(q manager.PillQuery) []dsa.ProcessInfo
	PillOutput(id string, lines int) (string, bool)
	PillOutputMatches(id string, re *regexp.Regexp) bool
	RunForAgent(owner, command, cwd, label string) manager.ExecuteResult
	SendInput(targetID, data string) error
	KillOrDismissProcess(processID string) bool
	RestartProcess(processID string) manager.ExecuteResult
	PillForPID(pid int) (string, bool)
	SetPillAttention(id string, on bool, reason string) error
}

// Server is the FR-22 control pipe. One goroutine per connection; requests on a connection run in order.
type Server struct {
	backend  Backend
	name     string
	identify func(pid int) (string, bool) // caller pill by FR-9 job membership; replaceable in tests
	pollEach time.Duration

	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
	closed   bool
	wg       sync.WaitGroup

	connections atomic.Uint64
	calls       atomic.Uint64
	denied      atomic.Uint64
}

// NewServer prepares a server for this InTerm process: `\\.\pipe\interm-<pid>`.
func NewServer(b Backend) *Server {
	return &Server{
		backend:  b,
		name:     fmt.Sprintf(`\\.\pipe\interm-%d`, os.Getpid()),
		identify: b.PillForPID,
		pollEach: 100 * time.Millisecond,
		conns:    map[net.Conn]struct{}{},
	}
}

// Name is the pipe address handed to pills as INTERM_PIPE.
func (s *Server) Name() string { return s.name }

// Stats are the FR-11 Inspector counters.
func (s *Server) Stats() dsa.ControlStats {
	s.mu.Lock()
	listening := s.listener != nil && !s.closed
	s.mu.Unlock()
	return dsa.ControlStats{
		Listening:   listening,
		Connections: s.connections.Load(),
		Calls:       s.calls.Load(),
		Denied:      s.denied.Load(),
	}
}

// pipeSDDL grants the pipe only to the current user and SYSTEM, and denies network logons outright.
// go-winio also sets PIPE_REJECT_REMOTE_CLIENTS.
func pipeSDDL() (string, error) {
	tok := windows.GetCurrentProcessToken()
	user, err := tok.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("current user: %w", err)
	}
	return fmt.Sprintf("D:P(D;;GA;;;NU)(A;;GA;;;%s)(A;;GA;;;SY)", user.User.Sid.String()), nil
}

// Start listens on the pipe and serves connections in the background.
func (s *Server) Start() error {
	sddl, err := pipeSDDL()
	if err != nil {
		return err
	}
	l, err := winio.ListenPipe(s.name, &winio.PipeConfig{
		SecurityDescriptor: sddl,
		InputBufferSize:    64 << 10,
		OutputBufferSize:   64 << 10,
	})
	if err != nil {
		return fmt.Errorf("control pipe %s: %w", s.name, err)
	}
	s.mu.Lock()
	s.listener = l
	s.mu.Unlock()
	s.wg.Add(1)
	go s.acceptLoop(l)
	return nil
}

// Close stops listening and drops open connections.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	l := s.listener
	for c := range s.conns {
		_ = c.Close()
	}
	s.mu.Unlock()
	var err error
	if l != nil {
		err = l.Close()
	}
	s.wg.Wait()
	return err
}

func (s *Server) acceptLoop(l net.Listener) {
	defer s.wg.Done()
	for {
		c, err := l.Accept()
		if err != nil {
			if errors.Is(err, winio.ErrPipeListenerClosed) || errors.Is(err, net.ErrClosed) {
				return
			}
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			_ = c.Close()
			return
		}
		s.conns[c] = struct{}{}
		s.mu.Unlock()
		s.connections.Add(1)
		s.wg.Add(1)
		go s.serveConn(c)
	}
}

// callerOf resolves the connecting process to the pill whose job contains it ("" = not inside InTerm).
func (s *Server) callerOf(c net.Conn) string {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return ""
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(windows.Handle(f.Fd()), &pid); err != nil || pid == 0 {
		return ""
	}
	id, _ := s.identify(int(pid))
	return id
}

func (s *Server) serveConn(c net.Conn) {
	defer s.wg.Done()
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
		_ = c.Close()
	}()

	caller := s.callerOf(c)
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 64<<10), maxLineBytes)
	w := bufio.NewWriter(c)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		resp, reply := s.handleLine(caller, []byte(line))
		if !reply {
			continue
		}
		b, err := json.Marshal(resp)
		if err != nil {
			b, _ = json.Marshal(response{JSONRPC: "2.0", ID: resp.ID, Error: newError(CodeInternal, "encode: %v", err)})
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}
	}
}

// handleLine decodes one request and dispatches it. Requests without an id are notifications: no reply.
func (s *Server) handleLine(caller string, line []byte) (response, bool) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: newError(CodeParseError, "parse error: %v", err)}, true
	}
	id := req.ID
	reply := len(id) > 0
	if !reply {
		id = json.RawMessage("null")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return response{JSONRPC: "2.0", ID: id, Error: newError(CodeInvalidRequest, "invalid request: jsonrpc must be \"2.0\" and method is required")}, true
	}
	s.calls.Add(1)
	result, rpcErr := s.dispatch(caller, req.Method, req.Params)
	if rpcErr != nil && rpcErr.Code == CodePermissionDenied {
		s.denied.Add(1)
	}
	if rpcErr != nil {
		return response{JSONRPC: "2.0", ID: id, Error: rpcErr}, reply
	}
	return response{JSONRPC: "2.0", ID: id, Result: result}, reply
}

func decode[T any](raw json.RawMessage) (T, *Error) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, newError(CodeInvalidParams, "invalid params: %v", err)
	}
	return v, nil
}

func (s *Server) dispatch(caller, method string, raw json.RawMessage) (any, *Error) {
	switch method {
	case MethodList:
		return map[string]any{"pills": redactAll(caller, s.backend.ListPills())}, nil

	case MethodStatus:
		p, e := decode[IDParams](raw)
		if e != nil {
			return nil, e
		}
		info, err := s.pill(p.ID)
		if err != nil {
			return nil, err
		}
		return redact(caller, info), nil

	case MethodSearch:
		q, e := decode[manager.PillQuery](raw)
		if e != nil {
			return nil, e
		}
		return map[string]any{"pills": redactAll(caller, s.backend.SearchPills(q))}, nil

	case MethodOutput:
		p, e := decode[OutputParams](raw)
		if e != nil {
			return nil, e
		}
		if _, err := s.pill(p.ID); err != nil {
			return nil, err
		}
		out, _ := s.backend.PillOutput(p.ID, p.Lines)
		return map[string]any{"id": p.ID, "output": out}, nil

	case MethodWait:
		p, e := decode[WaitParams](raw)
		if e != nil {
			return nil, e
		}
		return s.wait(caller, p)

	case MethodRun:
		p, e := decode[RunParams](raw)
		if e != nil {
			return nil, e
		}
		return s.run(caller, p)

	case MethodInput:
		p, e := decode[InputParams](raw)
		if e != nil {
			return nil, e
		}
		if _, err := s.owned(caller, p.ID); err != nil {
			return nil, err
		}
		if err := s.backend.SendInput(p.ID, p.Text); err != nil {
			return nil, newError(CodeInternal, "input: %v", err)
		}
		return map[string]any{"id": p.ID, "sent": len(p.Text)}, nil

	case MethodKill:
		p, e := decode[IDParams](raw)
		if e != nil {
			return nil, e
		}
		if _, err := s.owned(caller, p.ID); err != nil {
			return nil, err
		}
		s.backend.KillOrDismissProcess(p.ID)
		return map[string]any{"id": p.ID, "killed": true}, nil

	case MethodRestart:
		p, e := decode[IDParams](raw)
		if e != nil {
			return nil, e
		}
		if _, err := s.owned(caller, p.ID); err != nil {
			return nil, err
		}
		res := s.backend.RestartProcess(p.ID)
		if !res.Started {
			return nil, newError(CodeInternal, "restart failed: %s", res.Error)
		}
		return map[string]any{"id": res.ProcessID, "restartedFrom": p.ID}, nil

	case MethodAttend:
		p, e := decode[AttentionParams](raw)
		if e != nil {
			return nil, e
		}
		if caller == "" {
			return nil, newError(CodePermissionDenied, "permission denied: the caller is not running inside an InTerm pill")
		}
		if err := s.backend.SetPillAttention(caller, !p.Clear, p.Reason); err != nil {
			return nil, newError(CodeNotFound, "attention: %v", err)
		}
		return map[string]any{"id": caller, "attention": !p.Clear}, nil
	}
	return nil, newError(CodeMethodNotFound, "method not found: %s", method)
}

func (s *Server) pill(id string) (dsa.ProcessInfo, *Error) {
	if strings.TrimSpace(id) == "" {
		return dsa.ProcessInfo{}, newError(CodeInvalidParams, "invalid params: id is required")
	}
	info, ok := s.backend.PillStatus(id)
	if !ok {
		return dsa.ProcessInfo{}, newError(CodeNotFound, "no pill with id %q", id)
	}
	return info, nil
}

// owned enforces D4: input, kill and restart only on pills the calling pill started.
func (s *Server) owned(caller, id string) (dsa.ProcessInfo, *Error) {
	info, err := s.pill(id)
	if err != nil {
		return info, err
	}
	if caller == "" {
		return info, newError(CodePermissionDenied, "permission denied: the caller is not running inside an InTerm pill (read-only access)")
	}
	if info.OwnerID != caller {
		return info, newError(CodePermissionDenied, "permission denied: pill %s (%s) was not started by the calling pill %s. "+
			"Ask the user to stop or change it; do not stop or alter its processes by other means (Stop-Process, taskkill, killing its port)", id, info.Label, caller)
	}
	return info, nil
}

func (s *Server) run(caller string, p RunParams) (any, *Error) {
	if caller == "" {
		return nil, newError(CodePermissionDenied, "permission denied: the caller is not running inside an InTerm pill (read-only access)")
	}
	if strings.TrimSpace(p.Command) == "" {
		return nil, newError(CodeInvalidParams, "invalid params: command is required")
	}
	res := s.backend.RunForAgent(caller, p.Command, p.Cwd, p.Label)
	if res.Collision != nil {
		label := res.Collision.ExistingProcessID
		if info, ok := s.backend.PillStatus(res.Collision.ExistingProcessID); ok {
			label = info.Label
		}
		e := newError(CodeCollision, "already running in pill %s (%s); use it, or stop it first", res.Collision.ExistingProcessID, label)
		e.Data, _ = json.Marshal(res.Collision)
		return nil, e
	}
	if !res.Started || res.ProcessID == "" {
		msg := res.Error
		if msg == "" {
			msg = "the command did not start"
		}
		return nil, newError(CodeInternal, "run failed: %s", msg)
	}
	return map[string]any{"id": res.ProcessID, "owner": caller}, nil
}

// wait polls the pill until the condition holds, it can no longer hold (the pill exited), or the timeout.
func (s *Server) wait(caller string, p WaitParams) (any, *Error) {
	if _, err := s.pill(p.ID); err != nil {
		return nil, err
	}
	var re *regexp.Regexp
	switch p.Until {
	case UntilExit, UntilPort:
	case UntilPattern:
		if p.Pattern == "" {
			return nil, newError(CodeInvalidParams, "invalid params: pattern is required for until=pattern")
		}
		var err error
		if re, err = regexp.Compile(p.Pattern); err != nil {
			return nil, newError(CodeInvalidParams, "invalid params: pattern: %v", err)
		}
	default:
		return nil, newError(CodeInvalidParams, "invalid params: until must be exit, port or pattern")
	}
	timeout := p.TimeoutMs
	if timeout <= 0 {
		timeout = DefaultWaitMs
	}
	if timeout > MaxWaitMs {
		timeout = MaxWaitMs
	}
	deadline := time.Now().Add(time.Duration(timeout) * time.Millisecond)
	for {
		info, ok := s.backend.PillStatus(p.ID)
		if !ok {
			return nil, newError(CodeNotFound, "pill %s was removed while waiting", p.ID)
		}
		running := info.Status == dsa.ProcessRunning
		var reached bool
		switch p.Until {
		case UntilExit:
			reached = !running
		case UntilPort:
			reached = info.Port > 0
		case UntilPattern:
			reached = s.backend.PillOutputMatches(p.ID, re)
		}
		if reached {
			return map[string]any{"reached": true, "until": p.Until, "pattern": p.Pattern, "pill": redact(caller, info)}, nil
		}
		if !running {
			return map[string]any{"reached": false, "until": p.Until, "reason": "exited", "pill": redact(caller, info)}, nil
		}
		if time.Now().After(deadline) {
			e := newError(CodeTimeout, "timed out after %d ms waiting for %s on pill %s", timeout, p.Until, p.ID)
			e.Data, _ = json.Marshal(info)
			return nil, e
		}
		time.Sleep(s.pollEach)
	}
}

// redact hides the Windows PID of pills the caller didn't start, so agents aren't handed the means to work
// around D4 with Stop-Process (S13 gate finding). A speed bump, not a boundary: same-user processes can
// still enumerate processes; the real guard is the denial message and the agent instructions.
func redact(caller string, info dsa.ProcessInfo) dsa.ProcessInfo {
	if caller == "" || info.OwnerID != caller {
		info.PID = 0
	}
	return info
}

func redactAll(caller string, pills []dsa.ProcessInfo) []dsa.ProcessInfo {
	out := make([]dsa.ProcessInfo, len(pills))
	for i, p := range pills {
		out[i] = redact(caller, p)
	}
	return out
}
