//go:build !darwin && (!windows || (!amd64 && !arm64))

package nativebin

import "errors"

func Read(string) ([]byte, error) { return nil, errors.New("unsupported native renderer") }

func PreviewProtocolVersion() int { return 1 }
