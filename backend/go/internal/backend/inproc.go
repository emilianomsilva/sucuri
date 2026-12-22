package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"sucuri/worker/internal/store"
)

// EventHandler receives in-process backend events.
type EventHandler func(event string, jobID any, streamID any, params any)

// Module is an in-process backend module used by the agnostic UI bridge.
// It shares the same store and handlers as the stdio sucuri-worker.
type Module struct {
	module    string
	srv       *Server
	closeOnce sync.Once
}

// NewModule constructs a module without stdio framing, delivering events to
// handler. All modules in a bridge process should share one *store.Store.
func NewModule(module string, st *store.Store, ctx context.Context, handler EventHandler) *Module {
	if st == nil {
		st = store.New()
	}
	srv := NewServer(module, nil, st, ctx)
	if handler != nil {
		srv.eventSink = func(event string, jobID any, streamID any, params any) {
			handler(event, jobID, streamID, normalizeJSONValue(params))
		}
	}
	return &Module{module: module, srv: srv}
}

// ModuleName returns the module id served by this runtime.
func (m *Module) ModuleName() string { return m.module }

// Close cancels jobs and background goroutines belonging to the module.
func (m *Module) Close() {
	m.closeOnce.Do(func() { m.srv.Close() })
}

// Call dispatches one module method using JSON-compatible params and returns
// a normalized JSON object result.
func (m *Module) Call(id, method string, params map[string]any) (map[string]any, error) {
	if params == nil {
		params = map[string]any{}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, invalidf("invalid params: %v", err)
	}
	p, err := decodeParams(raw)
	if err != nil {
		return nil, err
	}
	res, err := m.srv.dispatch(normalizeMethod(method), id, p)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return map[string]any{}, nil
	}
	norm := normalizeJSONValue(res)
	if obj, ok := norm.(map[string]any); ok {
		return obj, nil
	}
	// Protocol responses are always objects; keep compatibility with methods
	// returning a raw value.
	return map[string]any{"value": norm}, nil
}

// ErrorCode exposes the protocol error code of an error returned by Call.
func ErrorCode(err error) (string, bool) {
	code, _, _ := ErrorInfo(err)
	return code, code != ""
}

// ErrorInfo exposes the normalized wire error details of an error from Call.
func ErrorInfo(err error) (code, message string, retryable bool) {
	if err == nil {
		return "", "", false
	}
	we := toWireError(err)
	if we == nil {
		return "internal_error", err.Error(), false
	}
	return we.Code, we.Message, we.Retryable
}

func normalizeJSONValue(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil
	}
	return out
}
