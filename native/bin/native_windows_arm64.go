package nativebin

import (
	"embed"
	"strings"
)

//go:embed windows-arm64/*
var nativeFiles embed.FS

func Read(name string) ([]byte, error) {
	return nativeFiles.ReadFile("windows-arm64/" + name)
}

func PreviewProtocolVersion() int {
	b, err := nativeFiles.ReadFile("windows-arm64/preview-protocol")
	if err == nil && strings.TrimSpace(string(b)) == "2" {
		return 2
	}
	return 1
}
