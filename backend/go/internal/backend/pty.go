package backend

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"sucuri/worker/internal/protocol"
)

type PTYState struct {
	s        *Server
	mu       sync.Mutex
	sessions map[string]*ptySession
}

func newPTYState(s *Server) *PTYState {
	return &PTYState{s: s, sessions: make(map[string]*ptySession)}
}

func (ps *PTYState) close() {
	ps.mu.Lock()
	sessions := make([]*ptySession, 0, len(ps.sessions))
	for _, sess := range ps.sessions {
		sessions = append(sessions, sess)
	}
	ps.sessions = make(map[string]*ptySession)
	ps.mu.Unlock()
	for _, sess := range sessions {
		sess.close()
	}
}

type ptySession struct {
	id       string
	master   *os.File
	cmd      *exec.Cmd
	mu       sync.Mutex
	closed   bool
	exitOnce sync.Once
	waitOnce sync.Once
	doneCh   chan struct{}
}

func (ps *PTYState) open(p Params) (map[string]any, error) {
	id := p.FirstStr("id", "session_id")
	if id == "" {
		id = "main"
	}
	shell := p.FirstStr("shell", "app")
	if shell == "" {
		shell = os.Getenv("SHELL")
	}
	if shell == "" {
		shell = "/bin/sh"
	}
	cwd := p.Str("cwd")
	cols := p.Int("cols", 80)
	rows := p.Int("rows", 24)
	sess, err := startPTY(id, shell, cwd, cols, rows)
	if err != nil {
		return nil, err
	}
	ps.mu.Lock()
	if old := ps.sessions[id]; old != nil {
		ps.mu.Unlock()
		old.close()
		ps.mu.Lock()
	}
	ps.sessions[id] = sess
	ps.mu.Unlock()
	go ps.pump(sess)
	return map[string]any{"ok": true}, nil
}

func (ps *PTYState) pump(sess *ptySession) {
	defer sess.finish()
	buf := make([]byte, 8192)
	for {
		n, err := sess.master.Read(buf)
		if n > 0 {
			chunk := sanitizeUTF8(buf[:n])
			ps.s.emit("pty.data", sess.id, sess.id, map[string]any{
				"id": sess.id, "chunk": chunk,
			})
		}
		if err != nil {
			break
		}
	}
	code := -1
	if sess.cmd != nil {
		sess.waitOnce.Do(func() {
			code = exitCodeOf(sess.cmd.Wait())
		})
	}
	ps.s.emit("pty.exit", sess.id, sess.id, map[string]any{
		"id": sess.id, "exit_code": code,
	})
	ps.mu.Lock()
	if ps.sessions[sess.id] == sess {
		delete(ps.sessions, sess.id)
	}
	ps.mu.Unlock()
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ws.ExitStatus()
		}
		return ee.ExitCode()
	}
	return -1
}

func (sess *ptySession) finish() {
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return
	}
	sess.closed = true
	sess.mu.Unlock()
	if sess.master != nil {
		_ = sess.master.Close()
	}
	if sess.cmd != nil {
		sess.waitOnce.Do(func() { _ = sess.cmd.Wait() })
	}
}

func (sess *ptySession) close() {
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return
	}
	sess.closed = true
	cmd := sess.cmd
	master := sess.master
	sess.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		_ = cmd.Process.Kill()
	}
	if master != nil {
		_ = master.Close()
	}
	if cmd != nil {
		sess.waitOnce.Do(func() { _ = cmd.Wait() })
	}
}

func (ps *PTYState) dispatch(method string, p Params) (any, error) {
	switch method {
	case "pty.open":
		return ps.open(p)
	case "pty.write":
		id := p.FirstStr("id", "session_id")
		if id == "" {
			id = "main"
		}
		ps.mu.Lock()
		sess := ps.sessions[id]
		ps.mu.Unlock()
		if sess == nil {
			return nil, errf(protocol.ErrNotFound, "no PTY session %s", id)
		}
		data := p.FirstStr("data", "chunk")
		sess.mu.Lock()
		defer sess.mu.Unlock()
		if sess.closed || sess.master == nil {
			return nil, errf(protocol.ErrClosed, "PTY session is closed")
		}
		if _, err := sess.master.WriteString(data); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case "pty.resize":
		id := p.FirstStr("id", "session_id")
		if id == "" {
			id = "main"
		}
		ps.mu.Lock()
		sess := ps.sessions[id]
		ps.mu.Unlock()
		if sess == nil {
			return nil, errf(protocol.ErrNotFound, "no PTY session %s", id)
		}
		cols := p.Int("cols", 80)
		rows := p.Int("rows", 24)
		sess.mu.Lock()
		defer sess.mu.Unlock()
		if sess.master != nil {
			_ = setPTYSize(sess.master.Fd(), cols, rows)
		}
		return map[string]any{}, nil
	case "pty.close":
		id := p.FirstStr("id", "session_id")
		if id == "" {
			id = "main"
		}
		ps.mu.Lock()
		sess := ps.sessions[id]
		delete(ps.sessions, id)
		ps.mu.Unlock()
		if sess != nil {
			sess.close()
		}
		return map[string]any{}, nil
	default:
		return nil, unsupported(method)
	}
}

func (s *Server) dispatchPTY(method string, p Params) (any, error) {
	return s.ptyState.dispatch(method, p)
}

var _ = context.Background
var _ = fmt.Sprintf
