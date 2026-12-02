//go:build unix

package main

import (
	"os/signal"
	"syscall"
)

func init() {
	// A desktop/engine pipe is a supervised connection. Let Write return EPIPE
	// so cancellation and child reaping run even when the pipe is stdout (fd 1).
	// Go's default SIGPIPE action on stdout would terminate before those defers.
	signal.Ignore(syscall.SIGPIPE)
}
