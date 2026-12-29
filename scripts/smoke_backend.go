//go:build ignore

// Smoke-test the built Sucuri backend sidecars over Protocol v1 without any
// external dependencies. Usage:
//
//	go run scripts/smoke_backend.go <version> <blood-worker> <go-worker> <blood-bridge> <go-bridge>
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

type frame struct {
	Type   string         `json:"type"`
	ID     string         `json:"id"`
	Result map[string]any `json:"result"`
	Error  map[string]any `json:"error"`
}

func probe(path string, args []string, timeout time.Duration) (map[string]any, error) {
	payload, err := json.Marshal(map[string]any{
		"type":   "request",
		"id":     "1",
		"method": "protocol.hello",
		"params": map[string]any{"protocol_version": 1},
	})
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	if err := binary.Write(stdin, binary.BigEndian, uint32(len(payload))); err != nil {
		return nil, err
	}
	if _, err := stdin.Write(payload); err != nil {
		return nil, err
	}
	_ = stdin.Close()

	type readResult struct {
		frame frame
		err   error
	}
	ch := make(chan readResult, 1)
	go func() {
		var hdr uint32
		if err := binary.Read(stdout, binary.BigEndian, &hdr); err != nil {
			ch <- readResult{err: err}
			return
		}
		if hdr == 0 || hdr > 16<<20 {
			ch <- readResult{err: fmt.Errorf("invalid frame length %d", hdr)}
			return
		}
		data := make([]byte, hdr)
		if _, err := io.ReadFull(stdout, data); err != nil {
			ch <- readResult{err: err}
			return
		}
		var fr frame
		if err := json.Unmarshal(data, &fr); err != nil {
			ch <- readResult{err: err}
			return
		}
		ch <- readResult{frame: fr}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, fmt.Errorf("%w (stderr: %s)", r.err, bytes.TrimSpace(stderr.Bytes()))
		}
		if r.frame.Error != nil {
			return nil, fmt.Errorf("protocol error: %v", r.frame.Error)
		}
		return r.frame.Result, nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("timed out waiting for protocol.hello")
	}
}

func requireField(label string, got map[string]any, key, want string) error {
	val, ok := got[key].(string)
	if !ok || val != want {
		return fmt.Errorf("%s: %s = %v, want %q", label, key, got[key], want)
	}
	return nil
}

func main() {
	if len(os.Args) != 6 {
		fmt.Fprintln(os.Stderr, "usage: smoke_backend.go <version> <blood-worker> <go-worker> <blood-bridge> <go-bridge>")
		os.Exit(2)
	}
	version := os.Args[1]
	bloodWorker, goWorker, bloodBridge, goBridge := os.Args[2], os.Args[3], os.Args[4], os.Args[5]
	type test struct {
		label string
		path  string
		args  []string
		key   string
		want  string
		ver   string
	}
	tests := []test{
		{"blood worker", bloodWorker, []string{"fs"}, "backend", "blood", version},
		{"go worker", goWorker, []string{"fs"}, "backend", "go", version},
		{"blood bridge", bloodBridge, nil, "bridge", "sucuri-bridge", version},
		{"go bridge", goBridge, nil, "bridge", "sucuri-bridge", version},
	}
	failed := false
	for _, tc := range tests {
		res, err := probe(tc.path, tc.args, 15*time.Second)
		if err != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s (%s): %v\n", tc.label, tc.path, err)
			failed = true
			continue
		}
		if err := requireField(tc.label, res, tc.key, tc.want); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL", err)
			failed = true
			continue
		}
		verKey := "bridge_version"
		if len(tc.args) > 0 {
			verKey = "module_version"
		}
		if err := requireField(tc.label, res, verKey, tc.ver); err != nil {
			fmt.Fprintln(os.Stderr, "FAIL", err)
			failed = true
			continue
		}
		fmt.Printf("PASS %s: %s=%s %s=%s\n", tc.label, tc.key, res[tc.key], verKey, res[verKey])
	}
	if failed {
		os.Exit(1)
	}
}
