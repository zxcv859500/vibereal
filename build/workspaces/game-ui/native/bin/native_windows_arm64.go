package nativebin

import "embed"

//go:embed windows-arm64/*
var nativeFiles embed.FS

func Read(name string) ([]byte, error) {
	return nativeFiles.ReadFile("windows-arm64/" + name)
}
