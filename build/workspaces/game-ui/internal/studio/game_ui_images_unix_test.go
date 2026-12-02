//go:build !windows

package studioapp

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestGameUIImageRejectsSymlinkAndFIFOWithoutOpeningBlockingInput(t *testing.T) {
	raw := gameUITestPNG(t, 2, 1)
	source := gameUIImageSource(t, raw)
	link := filepath.Join(t.TempDir(), "link.png")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readGameUIImage(link); err == nil {
		t.Fatal("symlink imported")
	}
	if f, err := openGameUIImageFile(link); err == nil {
		f.Close()
		t.Fatal("final symlink followed after preflight")
	}
	fifo := filepath.Join(t.TempDir(), "pipe.png")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readGameUIImage(fifo); err == nil {
		t.Fatal("FIFO imported")
	}
	// If an attacker changes the selected inode to a FIFO between Lstat and
	// open, the platform helper must return immediately for subsequent rejection.
	f, err := openGameUIImageFile(fifo)
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat()
	f.Close()
	if err != nil || info.Mode().IsRegular() {
		t.Fatal("FIFO helper did not preserve type for post-open rejection", err)
	}
	assertGameUIImageSource(t, source, raw)
}
