//go:build !windows

package studioapp

import (
	"os"
	"syscall"
)

// A path swapped to a FIFO between Lstat and open must not block the host.
// O_NOFOLLOW likewise refuses a final-component symlink swap. The caller
// verifies the opened handle is the same regular file before reading bytes.
func openGameUIImageFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
