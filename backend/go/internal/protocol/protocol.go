// Package protocol implements the Sucuri Protocol v1 framing and envelopes.
package protocol

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	// MaxFrameBytes is the protocol frame payload limit (16 MiB).
	MaxFrameBytes = 16 * 1024 * 1024
	// ProtocolVersion is the only wire protocol version supported.
	ProtocolVersion = 1
)

// Error codes defined by contracts/protocol_v1.schema.json.
const (
	ErrInvalidRequest    = "invalid_request"
	ErrUnsupportedMethod = "unsupported_method"
	ErrUnsupportedVer    = "unsupported_version"
	ErrInvalidPath       = "invalid_path"
	ErrNotFound          = "not_found"
	ErrPermissionDenied  = "permission_denied"
	ErrAlreadyExists     = "already_exists"
	ErrConflict          = "conflict"
	ErrCancelled         = "cancelled"
	ErrTimeout           = "timeout"
	ErrOverloaded        = "overloaded"
	ErrClosed            = "closed"
	ErrIOError           = "io_error"
	ErrInternalError     = "internal_error"
)

// ErrorCodes is the canonical error-code list advertised in hello.
var ErrorCodes = []string{
	ErrInvalidRequest, ErrUnsupportedMethod, ErrUnsupportedVer, ErrInvalidPath,
	ErrNotFound, ErrPermissionDenied, ErrAlreadyExists, ErrConflict, ErrCancelled,
	ErrTimeout, ErrOverloaded, ErrClosed, ErrIOError, ErrInternalError,
}

// Request is a client -> worker request frame.
type Request struct {
	Type   string          `json:"type"`
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// Error is the wire error object.
type Error struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

// ErrorResponse is an error frame.
type ErrorResponse struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	JobID any    `json:"job_id,omitempty"`
	Error Error  `json:"error"`
}

// Response is a successful result frame.
type Response struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Result any    `json:"result"`
}

// Event is an asynchronous worker -> core event frame.
type Event struct {
	Type     string `json:"type"`
	Event    string `json:"event"`
	Seq      uint64 `json:"seq"`
	JobID    any    `json:"job_id,omitempty"`
	StreamID any    `json:"stream_id,omitempty"`
	Params   any    `json:"params"`
}

// Conn reads and writes length-prefixed JSON frames.
type Conn struct {
	r  *bufio.Reader
	w  *bufio.Writer
	mu sync.Mutex
}

// NewConn wraps stdio or any stream pair.
func NewConn(r io.Reader, w io.Writer) *Conn {
	return &Conn{r: bufio.NewReaderSize(r, 64*1024), w: bufio.NewWriterSize(w, 64*1024)}
}

// ReadFrame reads one length-prefixed frame payload.
func (c *Conn) ReadFrame() ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(c.r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > MaxFrameBytes {
		return nil, fmt.Errorf("invalid frame length %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(c.r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// WriteFrame marshals v and writes one length-prefixed frame, flushing it.
func (c *Conn) WriteFrame(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(payload) > MaxFrameBytes {
		return errors.New("frame exceeds protocol maximum")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	if _, err := c.w.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := c.w.Write(payload); err != nil {
		return err
	}
	return c.w.Flush()
}
