//go:build darwin || linux

package savegame

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestStoreRejectsFIFOAndWritableLock(t *testing.T) {
	for _, kind := range []string{"fifo", "writableLock"} {
		t.Run(kind, func(t *testing.T) {
			s, _ := testStore(t)
			if kind == "fifo" {
				if err := syscall.Mkfifo(filepath.Join(s.root.Name(), indexName("manual-1")), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := s.Inspect(context.Background(), "manual-1"); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(filepath.Join(s.root.Name(), ".lock"), 0666); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Load(context.Background(), "manual-1"); !errors.Is(err, ErrUnsafePath) {
				t.Fatal("unsafe file accepted", err)
			}
		})
	}
}
