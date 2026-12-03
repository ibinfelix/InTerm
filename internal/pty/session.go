//go:build windows

package pty

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
)

// SessionOptions configures a new Windows ConPTY session.
type SessionOptions struct {
	Command     string
	Cwd         string
	Cols        int
	Rows        int
	Env         []string
	ShellPath   string
	OnChunk     func(data []byte)
	OnExit      func(exitCode int, err error)
	RawCommand  bool // If true, executes Command directly without wrapping in PowerShell
}

// Session manages a single Windows ConPTY child process with 16ms/4KB batched output
// and Windows Job Object process-tree cleanup.
type Session struct {
	mu      sync.Mutex
	cpty    *conPty
	job     *JobGuard
	batcher *Batcher
	pid     int
	created uint64 // root process creation time, for FR-22 ancestry matching (DEV-010)
	cwd     string
	closed  bool
	doneCh  chan struct{}
}

// StartSession spawns a PowerShell command inside Windows ConPTY and begins batched streaming.
func StartSession(opts SessionOptions) (*Session, error) {
	cols := opts.Cols
	if cols <= 0 {
		cols = 120
	}
	rows := opts.Rows
	if rows <= 0 {
		rows = 30
	}

	cwd := opts.Cwd
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}

	cmdLine := opts.Command
	if !opts.RawCommand {
		shellPath := opts.ShellPath
		if shellPath == "" {
			res, err := ResolvePowerShell()
			if err != nil {
				return nil, err
			}
			shellPath = res.Path
		}
		cmdLine = BuildInteractiveCommandLine(shellPath, opts.Command)
	}

	args := conPtyArgs{cols: cols, rows: rows, workDir: cwd}
	if len(opts.Env) > 0 {
		args.env = opts.Env
	}

	// Bundled Microsoft ConPTY when available, Windows built-in otherwise (DEV-008).
	c, err := startConPty(activeConpty(), cmdLine, args)
	if err != nil {
		return nil, fmt.Errorf("conpty start: %w", err)
	}

	pid := c.Pid()
	job, _ := AttachJobObject(pid) // Best-effort; taskkill /T /F serves as fallback

	batcher := NewBatcher(DefaultFlushInterval, DefaultFlushThreshold, func(chunk []byte) {
		if opts.OnChunk != nil {
			opts.OnChunk(chunk)
		}
	})

	sess := &Session{
		cpty:    c,
		job:     job,
		batcher: batcher,
		pid:     pid,
		created: processCreated(pid),
		cwd:     cwd,
		doneCh:  make(chan struct{}),
	}

	go sess.runIO(opts.OnExit)
	return sess, nil
}

func (s *Session) runIO(onExit func(exitCode int, err error)) {
	defer close(s.doneCh)

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 4096)
		for {
			n, err := s.cpty.Read(buf)
			if n > 0 {
				s.batcher.Write(buf[:n])
			}
			if err != nil {
				if err != io.EOF {
					// ConPTY returns error on pipe close after child exits.
				}
				return
			}
		}
	}()

	exitCode, waitErr := s.cpty.Wait(context.Background())

	// Close ConPTY handle so Read unblocks and drains remaining bytes cleanly.
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		_ = s.cpty.Close()
	}
	if s.job != nil {
		_ = s.job.Close()
		s.job = nil
	}
	s.mu.Unlock()

	<-readDone
	s.batcher.Close()

	if onExit != nil {
		onExit(int(exitCode), waitErr)
	}
}

// Write sends raw interactive input (keystrokes, Ctrl+C, responses) to ConPTY stdin.
func (s *Session) Write(data []byte) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return io.ErrClosedPipe
	}
	c := s.cpty
	s.mu.Unlock()

	_, err := c.Write(data)
	return err
}

// Resize updates the ConPTY terminal dimensions to match xterm.js FitAddon.
func (s *Session) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	c := s.cpty
	s.mu.Unlock()

	return c.Resize(cols, rows)
}

// Kill terminates the entire Windows process tree (FR-9) and closes the ConPTY session.
func (s *Session) Kill() error {
	s.mu.Lock()
	pid := s.pid
	job := s.job
	s.job = nil
	wasClosed := s.closed
	s.closed = true
	c := s.cpty
	s.mu.Unlock()

	errKill := KillProcessTree(pid, job)
	if !wasClosed && c != nil {
		_ = c.Close()
	}
	<-s.doneCh
	return errKill
}

// ContainsPID reports whether pid belongs to this session's process tree (its FR-9 Job Object).
func (s *Session) ContainsPID(pid int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.job.Contains(pid)
}

// IsRoot reports whether ref is this session's root process (same PID and creation time) while it runs.
func (s *Session) IsRoot(ref ProcRef) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.created != 0 && ref.PID == s.pid && ref.Created == s.created
}

// PID returns the OS process ID of the spawned ConPTY child process.
func (s *Session) PID() int {
	return s.pid
}

// Done returns a channel that closes once the process exits and output is flushed.
func (s *Session) Done() <-chan struct{} {
	return s.doneCh
}
