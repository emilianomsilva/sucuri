package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestReadWriteFrameFragmentedAndPipelined(t *testing.T) {
	var buf bytes.Buffer
	w := NewConn(strings.NewReader(""), &buf)
	if err := w.WriteFrame(Response{Type: "response", ID: "1", Result: map[string]any{"ok": true}}); err != nil {
		t.Fatalf("write: %v", err)
	}
	first := append([]byte(nil), buf.Bytes()...)
	buf.Reset()
	if err := w.WriteFrame(Response{Type: "response", ID: "2", Result: map[string]any{"ok": true}}); err != nil {
		t.Fatalf("write2: %v", err)
	}
	both := append(first, buf.Bytes()...)

	// Feed one byte at a time to exercise fragmented framing.
	r := NewConn(&oneByteReader{data: both}, &bytes.Buffer{})
	for i := 0; i < 2; i++ {
		raw, err := r.ReadFrame()
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		var resp Response
		if err := json.Unmarshal(raw, &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.ID != string(rune('1'+i)) {
			t.Fatalf("id = %q", resp.ID)
		}
	}

	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], 0)
	bad := NewConn(bytes.NewReader(hdr[:]), &bytes.Buffer{})
	if _, err := bad.ReadFrame(); err == nil {
		t.Fatal("zero frame accepted")
	}
	binary.BigEndian.PutUint32(hdr[:], MaxFrameBytes+1)
	bad = NewConn(bytes.NewReader(hdr[:]), &bytes.Buffer{})
	if _, err := bad.ReadFrame(); err == nil {
		t.Fatal("oversized frame accepted")
	}
}

type oneByteReader struct {
	data []byte
	pos  int
}

func (r *oneByteReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	p[0] = r.data[r.pos]
	r.pos++
	return 1, nil
}
