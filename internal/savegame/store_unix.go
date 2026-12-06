//go:build darwin || linux

package savegame

import (
	"errors"
	"os"
	"syscall"
)

func tryLock(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	return err == nil, err
}

func unlockFile(file *os.File)          { _ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN) }
func nonblockFlag() int                 { return syscall.O_NONBLOCK }
func syncDirectory(file *os.File) error { return file.Sync() }

func checkHandle(file *os.File, directory bool) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !safeMode(info, directory) {
		return ErrUnsafePath
	}
	// The namespace is private, and writable aliases of regular files cannot
	// silently become a second lock identity or a mutable generation elsewhere.
	if info.Mode().Perm()&0022 != 0 {
		return ErrUnsafePath
	}
	if !directory {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Nlink != 1 {
			return ErrUnsafePath
		}
	}
	return nil
}
