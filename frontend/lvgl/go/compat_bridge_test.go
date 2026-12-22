package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOptionalSubprocessBridgeCompatibility(t *testing.T) {
	root, _ := filepath.Abs("../../..")
	bridgePath := filepath.Join(root, "build", "backend", "go", "sucuri-bridge")
	if _, err := os.Stat(bridgePath); err != nil {
		t.Skipf("optional sucuri-bridge binary not built: %v", err)
	}
	b, err := StartBridge(bridgePath)
	if err != nil {
		t.Fatalf("start optional bridge: %v", err)
	}
	if _, err := b.Call("protocol.hello", map[string]any{"protocol_version": 1}, 3*time.Second); err != nil {
		b.Close()
		t.Fatalf("protocol.hello over optional bridge: %v", err)
	}
	b.Close()
}
