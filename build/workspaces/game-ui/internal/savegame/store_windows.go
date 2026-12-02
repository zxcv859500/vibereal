package savegame

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

var (
	storeKernel       = syscall.NewLazyDLL("kernel32.dll")
	storeLockFileEx   = storeKernel.NewProc("LockFileEx")
	storeUnlockFileEx = storeKernel.NewProc("UnlockFileEx")
)

func tryLock(file *os.File) (bool, error) {
	var overlapped syscall.Overlapped
	ok, _, err := storeLockFileEx.Call(file.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped))) // exclusive, fail immediately
	if ok != 0 {
		return true, nil
	}
	if errors.Is(err, syscall.Errno(33)) {
		return false, nil
	} // ERROR_LOCK_VIOLATION
	return false, err
}
func unlockFile(file *os.File) {
	var overlapped syscall.Overlapped
	storeUnlockFileEx.Call(file.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
}
func nonblockFlag() int { return 0 }
func checkHandle(file *os.File, directory bool) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !safeMode(info, directory) {
		return ErrUnsafePath
	}
	var native syscall.ByHandleFileInformation
	if err = syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return err
	}
	// os.FileMode intentionally treats some reparse tags (e.g. dedup) as
	// regular. Check native attributes on the opened handle as well.
	if native.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return ErrUnsafePath
	}
	if !directory && native.NumberOfLinks != 1 {
		return ErrUnsafePath
	}
	return nil
}
func syncDirectory(file *os.File) error {
	err := file.Sync()
	if errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, syscall.Errno(6)) || errors.Is(err, syscall.Errno(1)) || errors.Is(err, syscall.Errno(50)) {
		return errDirectorySyncUnavailable
	}
	return err
}
