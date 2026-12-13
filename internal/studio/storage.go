package studioapp

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

func writeJSONFile(path string, val any) error {
	b, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicFile(path, b)
}

func writeAtomicFile(path string, b []byte) error {
	return writeAtomicFileFromWriter(path, func(dst io.Writer) error {
		written, err := dst.Write(b)
		if err == nil && written != len(b) {
			return io.ErrShortWrite
		}
		return err
	})
}

func writeAtomicFileFromWriter(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = write(f); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
