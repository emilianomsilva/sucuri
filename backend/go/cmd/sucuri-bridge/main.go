package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"sucuri/worker/internal/bridge"
	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	conn := protocol.NewConn(os.Stdin, os.Stdout)
	srv := bridge.NewServer(ctx, conn, store.New())
	err := srv.Run()
	srv.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(os.Stderr, "sucuri-bridge: %v\n", err)
		os.Exit(1)
	}
}
