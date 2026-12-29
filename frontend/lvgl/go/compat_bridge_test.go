package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSubprocessBridgeCompatibility(t *testing.T) {
	root, _ := filepath.Abs("../../..")
	for _, backend := range []string{"blood", "go"} {
		bridgePath := filepath.Join(root, "build", "backend", backend, "sucuri-bridge")
		if _, err := os.Stat(bridgePath); err != nil {
			t.Logf("%s bridge not built: %v", backend, err)
			continue
		}
		t.Run(backend, func(t *testing.T) {
			b, err := StartBridge(bridgePath)
			if err != nil {
				t.Fatalf("start %s bridge: %v", backend, err)
			}
			defer b.Close()
			if _, err := b.Call("protocol.hello", map[string]any{"protocol_version": 1}, 3*time.Second); err != nil {
				t.Fatalf("protocol.hello over %s bridge: %v", backend, err)
			}
		})
	}
}
