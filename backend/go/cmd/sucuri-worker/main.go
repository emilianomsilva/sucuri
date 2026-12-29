package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"sucuri/worker/internal/backend"
	"sucuri/worker/internal/protocol"
	"sucuri/worker/internal/store"
)

func main() {
	module := ""
	if len(os.Args) > 1 {
		module = os.Args[1]
	}
	if module == "" {
		fmt.Fprintln(os.Stderr, "usage: sucuri-worker <module>")
		os.Exit(2)
	}
	conn := protocol.NewConn(os.Stdin, os.Stdout)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv := backend.NewServer(module, conn, store.New(), ctx)
	err := srv.Run()
	srv.Close()
	if err != nil && err.Error() != "EOF" {
		fmt.Fprintf(os.Stderr, "sucuri-worker[%s]: %v\n", module, err)
	}
}
