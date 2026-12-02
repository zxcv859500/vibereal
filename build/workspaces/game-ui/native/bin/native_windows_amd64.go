package nativebin

import "embed"

//go:embed windows-amd64/*
var nativeFiles embed.FS

func Read(name string) ([]byte, error) {
	return nativeFiles.ReadFile("windows-amd64/" + name)
}
