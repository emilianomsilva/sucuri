package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"sucuri/worker/appservice"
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

type inProcRequest struct {
	method string
	params map[string]any
	resp   chan bridgeResponse
}

type BridgeClient struct {
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	service     *appservice.Service
	cancel      context.CancelFunc
	inprocQueue chan inProcRequest
	events      chan BridgeEvent
	mu          sync.Mutex
	pending     map[string]chan bridgeResponse
	writeMu     sync.Mutex
	seq         atomic.Uint64
	closed      chan struct{}
	closeGo     sync.Once
}

func findBridgePath() string {
	if env := os.Getenv("SUCURI_BRIDGE"); env != "" {
		return env
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	home, _ := os.UserHomeDir()
	name := "sucuri-bridge"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidates := []string{
		filepath.Join(dir, name),
		filepath.Join(dir, "backend", "go", name),
		filepath.Join(dir, "..", "backend", "go", name),
		filepath.Join(dir, "..", "..", "backend", "go", name),
		filepath.Join(dir, "..", "..", "build", "backend", "go", name),
		filepath.Join(home, ".local", "lib", "sucuri", name),
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Programs", "Sucuri", name))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return name
}

// StartBridge starts the optional Protocol v1 subprocess bridge when a path is
// explicitly supplied (or SUCURI_BRIDGE is set). By default it creates an
// in-process backend service with no IPC or JSON serialization.
func StartBridge(path string) (*BridgeClient, error) {
	if path == "" {
		path = os.Getenv("SUCURI_BRIDGE")
	}
	if path == "" {
		return startInProcBridge(), nil
	}
	return startSubprocessBridge(path)
}

func startInProcBridge() *BridgeClient {
	b := &BridgeClient{
		inprocQueue: make(chan inProcRequest, 1024),
		events:      make(chan BridgeEvent, 4096),
		pending:     make(map[string]chan bridgeResponse),
		closed:      make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.service = appservice.New(ctx, func(event string, params map[string]any) {
		select {
		case b.events <- BridgeEvent{Event: event, Params: params}:
		case <-b.closed:
		}
	})
	go b.runInProcLoop()
	return b
}

// runInProcLoop dispatches in-process commands in FIFO order. This preserves
// the ordering semantics of sequential stdio requests while skipping all
// framing and JSON encoding; long backend jobs still run asynchronously
// inside the backend modules.
func (b *BridgeClient) runInProcLoop() {
	for {
		select {
		case <-b.closed:
			return
		case req := <-b.inprocQueue:
			res, err := b.service.Call(req.method, req.params)
			if req.resp == nil {
				continue
			}
			if err != nil {
				req.resp <- bridgeResponse{Error: map[string]any{"message": err.Error()}}
			} else {
				req.resp <- bridgeResponse{Result: res}
			}
		}
	}
}

func cloneParamsMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneParamValue(v)
	}
	return out
}

func cloneParamValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneParamsMap(x)
	case []any:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = cloneParamValue(it)
		}
		return out
	case []string:
		out := make([]string, len(x))
		copy(out, x)
		return out
	case map[string]string:
		out := make(map[string]string, len(x))
		for k, val := range x {
			out[k] = val
		}
		return out
	case map[string]bool:
		out := make(map[string]bool, len(x))
		for k, val := range x {
			out[k] = val
		}
		return out
	default:
		return v
	}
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
	if b.service != nil {
		req := inProcRequest{method: method, params: cloneParamsMap(params)}
		select {
		case b.inprocQueue <- req:
		case <-b.closed:
		}
		return id
	}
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
	if b.service != nil {
		ch := make(chan bridgeResponse, 1)
		req := inProcRequest{method: method, params: cloneParamsMap(params), resp: ch}
		select {
		case b.inprocQueue <- req:
		case <-b.closed:
			return nil, errors.New("bridge closed")
		}
		select {
		case resp := <-ch:
			if resp.Error != nil {
				msg, _ := resp.Error["message"].(string)
				if msg == "" {
					msg = "bridge error"
				}
				return nil, errors.New(msg)
			}
			return resp.Result, nil
		case <-time.After(timeout):
			return nil, errors.New("bridge timeout")
		case <-b.closed:
			return nil, errors.New("bridge closed")
		}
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
	if b.service != nil {
		if b.cancel != nil {
			b.cancel()
		}
		b.service.Close()
		b.markClosed()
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
