package studioapp

import (
	"os"
	"os/exec"
	"syscall"
)

func tryLock(f *os.File) bool {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}
func showError(message string) {
	_ = exec.Command("/usr/bin/osascript", "-e", `on run argv
display alert "Vibereal Studio" message (item 1 of argv)
end run`, message).Run()
}
