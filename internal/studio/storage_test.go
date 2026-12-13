package studioapp

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomicFileFromWriterReplacesOnlyAfterSuccessfulWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.html")
	if err := os.WriteFile(path, []byte("existing game"), 0600); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("export failed")
	err := writeAtomicFileFromWriter(path, func(dst io.Writer) error {
		if _, err := io.WriteString(dst, "partial game"); err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("writeAtomicFileFromWriter error = %v, want %v", err, wantErr)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "existing game" {
		t.Fatalf("failed writer changed destination: %q, %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("temporary file was left behind: %+v", entries)
	}
}

func TestWriteAtomicHTMLExportCapsOutputAndPreservesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.html")
	if err := os.WriteFile(path, []byte("existing game"), 0600); err != nil {
		t.Fatal(err)
	}
	err := writeAtomicHTMLExport(path, 5, func(dst io.Writer) error {
		_, err := io.WriteString(dst, "12345")
		if err != nil {
			return err
		}
		_, err = io.WriteString(dst, "6")
		return err
	})
	if !errors.Is(err, errHTMLExportTooLarge) {
		t.Fatalf("oversized export error = %v, want %v", err, errHTMLExportTooLarge)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "existing game" {
		t.Fatalf("oversized export changed destination: %q, %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("oversized export left a temporary file: %+v", entries)
	}
}
