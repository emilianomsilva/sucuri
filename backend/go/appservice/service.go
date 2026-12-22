// Package appservice exposes Sucuri's Go backend/bridge as an in-process API.
// It is the primary integration path for the C/LVGL frontend; the stdio
// sucuri-bridge binary remains available as an optional compatibility bridge.
package appservice

import (
	"context"
	"sync"

	"sucuri/worker/internal/bridge"
	"sucuri/worker/internal/store"
)

// Service owns one in-process backend bridge instance.
type Service struct {
	ctx    context.Context
	cancel context.CancelFunc
	srv    *bridge.Server
	once   sync.Once
}

// New creates an in-process backend service. Event callbacks are invoked from
// backend goroutines and must be safe for concurrent use; callers typically
// forward them to a buffered channel drained by the UI loop.
func New(parent context.Context, emit func(event string, params map[string]any)) *Service {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	srv := bridge.NewInProcServer(ctx, store.New(), emit)
	return &Service{ctx: ctx, cancel: cancel, srv: srv}
}

// Call dispatches one bridge/ui command and returns its result.
func (s *Service) Call(method string, params map[string]any) (map[string]any, error) {
	if s == nil || s.srv == nil {
		return nil, context.Canceled
	}
	return s.srv.Dispatch(method, params)
}

// Close stops backend modules and background jobs.
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		s.cancel()
		if s.srv != nil {
			s.srv.Close()
		}
	})
}
