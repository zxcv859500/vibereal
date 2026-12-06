// Command release_contract exposes the actual Go template-consumer contract to
// packaging tools. It never starts an editor, player, native UI or GPU device.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gamebundle"
)

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: release_contract describe|create|validate")
	}
	if args[0] == "describe" {
		return json.NewEncoder(out).Encode(gamebundle.CurrentContract())
	}
	if args[0] != "create" && args[0] != "validate" {
		return errors.New("usage: release_contract describe|create|validate")
	}
	raw, err := enginewire.ReadDocument(in, 4096)
	if err != nil {
		return err
	}
	var hashes map[string]string
	if args[0] == "create" {
		fields := "macos-universal windows-amd64 windows-arm64"
		if err := enginewire.Decode(raw, &hashes, fields, fields); err != nil {
			return err
		}
	} else {
		if err := gamebundle.ValidateCapabilities(raw); err != nil {
			return err
		}
		var manifest struct {
			Hashes map[string]string `json:"hashes"`
		}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return err
		}
		hashes = manifest.Hashes
	}
	data, err := gamebundle.CreateCapabilities(hashes)
	if err != nil {
		return err
	}
	n, err := out.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
