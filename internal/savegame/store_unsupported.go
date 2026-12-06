//go:build !darwin && !linux && !windows

package savegame

import (
	"errors"
	"os"
)

var errUnsupportedStore = errors.New("save store OS is unsupported")

func tryLock(*os.File) (bool, error)   { return false, errUnsupportedStore }
func unlockFile(*os.File)              {}
func nonblockFlag() int                { return 0 }
func checkHandle(*os.File, bool) error { return errUnsupportedStore }
func syncDirectory(*os.File) error     { return errUnsupportedStore }
