package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type BridgeEvent struct {
	Event  string
	Params map[string]any
}

type bridgeResponse struct {
	Result map[string]any
	Error  map[string]any
	Closed bool
}

type BridgeClient struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	events  chan BridgeEvent
	mu      sync.Mutex
	pending map[string]chan bridgeResponse
	writeMu sync.Mutex
	seq     atomic.Uint64
	closed  chan struct{}
	closeGo sync.Once
}

func findBridgePath() string {
	if env := os.Getenv("SUCURI_BRIDGE"); env != "" {
		return env
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	home, _ := os.UserHomeDir()
	name := "sucuri-bridge"
	goName := "sucuri-bridge-go"
	if runtime.GOOS == "windows" {
		name += ".exe"
		goName += ".exe"
	}
	blood := []string{
		filepath.Join(dir, name),
		filepath.Join(dir, "backend", "blood", name),
		filepath.Join(dir, "..", "backend", "blood", name),
		filepath.Join(dir, "..", "..", "backend", "blood", name),
		filepath.Join(dir, "..", "..", "build", "backend", "blood", name),
		filepath.Join(home, ".local", "lib", "sucuri", name),
	}
	legacyGo := []string{
		filepath.Join(dir, goName),
		filepath.Join(dir, "backend", "go", name),
		filepath.Join(dir, "..", "backend", "go", name),
		filepath.Join(dir, "..", "..", "backend", "go", name),
		filepath.Join(dir, "..", "..", "build", "backend", "go", name),
		filepath.Join(home, ".local", "lib", "sucuri", goName),
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		blood = append(blood,
			filepath.Join(cwd, "build", "backend", "blood", name),
			filepath.Join(cwd, "..", "build", "backend", "blood", name),
			filepath.Join(cwd, "..", "..", "build", "backend", "blood", name),
			filepath.Join(cwd, "..", "..", "..", "build", "backend", "blood", name),
			filepath.Join(cwd, "backend", "blood", name),
		)
		legacyGo = append(legacyGo,
			filepath.Join(cwd, "build", "backend", "go", name),
			filepath.Join(cwd, "..", "build", "backend", "go", name),
			filepath.Join(cwd, "..", "..", "build", "backend", "go", name),
			filepath.Join(cwd, "..", "..", "..", "build", "backend", "go", name),
			filepath.Join(cwd, "backend", "go", name),
		)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		blood = append(blood, filepath.Join(local, "Programs", "Sucuri", name))
		legacyGo = append(legacyGo, filepath.Join(local, "Programs", "Sucuri", goName))
	}
	var candidates []string
	if strings.EqualFold(os.Getenv("SUCURI_BACKEND"), "go") {
		candidates = append(candidates, legacyGo...)
		candidates = append(candidates, blood...)
	} else {
		candidates = append(candidates, blood...)
		candidates = append(candidates, legacyGo...)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return name
}

// StartBridge launches a backend bridge binary (Blood by default, or the
// maintained Go compatibility sidecar) using Protocol v1 over stdio.
func StartBridge(path string) (*BridgeClient, error) {
	if path == "" {
		path = findBridgePath()
	}
	return startSubprocessBridge(path)
}

func startSubprocessBridge(path string) (*BridgeClient, error) {
	cmd := exec.Command(path)
	prepareSubprocessCmd(cmd)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	b := &BridgeClient{
		cmd:     cmd,
		stdin:   stdin,
		events:  make(chan BridgeEvent, 4096),
		pending: make(map[string]chan bridgeResponse),
		closed:  make(chan struct{}),
	}
	go b.readLoop(stdout)
	go func() {
		_ = cmd.Wait()
		b.markClosed()
	}()
	return b, nil
}

func (b *BridgeClient) markClosed() {
	b.closeGo.Do(func() {
		close(b.closed)
		b.mu.Lock()
		for id, ch := range b.pending {
			select {
			case ch <- bridgeResponse{Closed: true}:
			default:
			}
			delete(b.pending, id)
		}
		b.mu.Unlock()
	})
}

func (b *BridgeClient) Events() <-chan BridgeEvent {
	return b.events
}

func (b *BridgeClient) readLoop(r io.Reader) {
	defer b.markClosed()
	for {
		var hdr [4]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(hdr[:])
		if n == 0 || n > 16*1024*1024 {
			return
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return
		}
		var fr struct {
			Type   string         `json:"type"`
			ID     string         `json:"id"`
			Event  string         `json:"event"`
			Params map[string]any `json:"params"`
			Result map[string]any `json:"result"`
			Error  map[string]any `json:"error"`
		}
		if err := json.Unmarshal(body, &fr); err != nil {
			continue
		}
		switch fr.Type {
		case "event":
			select {
			case b.events <- BridgeEvent{Event: fr.Event, Params: fr.Params}:
			case <-b.closed:
				return
			}
		case "response":
			b.deliver(fr.ID, bridgeResponse{Result: fr.Result})
		case "error":
			b.deliver(fr.ID, bridgeResponse{Error: fr.Error})
		}
	}
}

func (b *BridgeClient) deliver(id string, resp bridgeResponse) {
	b.mu.Lock()
	ch := b.pending[id]
	delete(b.pending, id)
	b.mu.Unlock()
	if ch != nil {
		ch <- resp
	}
}

func (b *BridgeClient) writeFrame(v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if _, err := b.stdin.Write(hdr[:]); err != nil {
		return err
	}
	_, err = b.stdin.Write(body)
	return err
}

func (b *BridgeClient) nextID() string {
	return fmt.Sprintf("ui%d", b.seq.Add(1))
}

func (b *BridgeClient) Request(method string, params map[string]any) string {
	if params == nil {
		params = map[string]any{}
	}
	id := b.nextID()
	err := b.writeFrame(map[string]any{
		"type": "request", "id": id, "method": method, "params": params,
	})
	if err != nil {
		return id
	}
	return id
}

func (b *BridgeClient) Call(method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	if params == nil {
		params = map[string]any{}
	}
	id := b.nextID()
	ch := make(chan bridgeResponse, 1)
	b.mu.Lock()
	b.pending[id] = ch
	b.mu.Unlock()
	if err := b.writeFrame(map[string]any{
		"type": "request", "id": id, "method": method, "params": params,
	}); err != nil {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		return nil, err
	}
	select {
	case resp := <-ch:
		if resp.Closed {
			return nil, errors.New("bridge closed")
		}
		if resp.Error != nil {
			msg, _ := resp.Error["message"].(string)
			if msg == "" {
				msg = "bridge error"
			}
			return nil, errors.New(msg)
		}
		return resp.Result, nil
	case <-time.After(timeout):
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		return nil, errors.New("bridge timeout")
	case <-b.closed:
		return nil, errors.New("bridge closed")
	}
}

func (b *BridgeClient) Close() {
	if b == nil {
		return
	}
	_, _ = b.Call("protocol.shutdown", map[string]any{}, 400*time.Millisecond)
	if b.stdin != nil {
		_ = b.stdin.Close()
	}
	select {
	case <-b.closed:
	case <-time.After(700 * time.Millisecond):
		if b.cmd != nil && b.cmd.Process != nil {
			_ = b.cmd.Process.Kill()
		}
	}
}
