//go:build windows

package studioapp

import (
	"errors"
	"os"
	"syscall"
)

func openGameUIImageFile(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// Open the reparse point itself instead of following a link introduced
	// after Lstat. The caller checks regular mode and file identity as well.
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	kind, err := syscall.GetFileType(h)
	if err != nil || kind != syscall.FILE_TYPE_DISK {
		_ = syscall.CloseHandle(h)
		return nil, errors.New("게임 UI 이미지는 일반 PNG 파일이어야 합니다.")
	}
	return os.NewFile(uintptr(h), path), nil
}
