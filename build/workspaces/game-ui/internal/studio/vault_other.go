//go:build !windows && !darwin

package studioapp

import "errors"

type systemVault struct{}

func (systemVault) save(string) (string, error) { return "", errors.New("unsupported OS") }
func (systemVault) read(string) (string, error) { return "", errors.New("unsupported OS") }
func (systemVault) remove(string) error         { return nil }
