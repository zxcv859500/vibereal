package nativebin

import (
	"embed"
	"strings"
)

//go:embed windows-amd64/*
var nativeFiles embed.FS

func Read(name string) ([]byte, error) {
	return nativeFiles.ReadFile("windows-amd64/" + name)
}

func PreviewProtocolVersion() int {
	b, err := nativeFiles.ReadFile("windows-amd64/preview-protocol")
	if err == nil && strings.TrimSpace(string(b)) == "2" {
		return 2
	}
	return 1
}
