package main

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
)

// buildStamp is set by the CMake build to the hash of the linked C UI archive
// so Go's build cache invalidates when regenerated C/font/icon assets change.
var buildStamp = "dev"

func main() {
	bridgePath := ""
	initialPath := ""
	explicit := false
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--bridge" && i+1 < len(args):
			bridgePath = args[i+1]
			i++
		case a == "--version":
			fmt.Println("sucuri-lvgl 1.0.0 (Go + C/LVGL 9.6.1)")
			return
		case a == "-h" || a == "--help":
			fmt.Println("Usage: sucuri-lvgl [--bridge PATH] [--select PATH] [PATH]")
			return
		case (a == "-s" || a == "--select") && i+1 < len(args):
			initialPath = args[i+1]
			explicit = true
			i++
		case a == "--":
			if i+1 < len(args) {
				initialPath = args[i+1]
				explicit = true
			}
			i = len(args)
		case !strings.HasPrefix(a, "-"):
			initialPath = a
			explicit = true
		}
	}
	if bridgePath != "" {
		_ = os.Setenv("SUCURI_BRIDGE", bridgePath)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !RuntimeInit() {
		os.Exit(1)
	}
	app := NewApp(initialPath, explicit)
	// Persist state on window close and on session termination signals.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	// Keep the window responsive while the bridge boots.
	for !RuntimeShouldQuit() && !app.quit {
		select {
		case <-sigCh:
			app.quit = true
			continue
		default:
		}
		app.pump()
		delay := RuntimePump()
		app.pump()
		if RuntimeShouldQuit() {
			break
		}
		if delay > 20 {
			delay = 20
		}
		if delay < 4 {
			delay = 4
		}
		RuntimeDelay(delay)
	}
	app.shutdown()
	RuntimeShutdown()
}
