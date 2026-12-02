package studioapp

import (
	"os"

	"syscall"
	"unsafe"
)

func tryLock(f *os.File) bool {
	overlap := syscall.Overlapped{}
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx").Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&overlap)))
	return ok != 0
}
func showError(message string) {
	msg, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("Vibereal Studio")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 16)
}
