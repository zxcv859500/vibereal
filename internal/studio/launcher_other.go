//go:build !darwin && !windows

package studioapp

import (
	"os"

	"syscall"
)

func tryLock(f *os.File) bool {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}
func showError(string) {}
