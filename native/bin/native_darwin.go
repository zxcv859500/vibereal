package nativebin

import (
	"embed"
	"strconv"
	"strings"
	"syscall"
)

//go:embed macos/*
var nativeFiles embed.FS

func Read(name string) ([]byte, error) {
	return nativeFiles.ReadFile("macos/" + name)
}

func PreviewProtocolVersion() int {
	b, err := nativeFiles.ReadFile("macos/preview-protocol")
	if err == nil && strings.TrimSpace(string(b)) == "2" {
		return 2
	}
	return 1
}

// Sokol’s Metal view uses CADisplayLink, introduced in macOS 14 (Darwin 23).
func MetalAvailable() bool {
	release, err := syscall.Sysctl("kern.osrelease")
	major, _ := strconv.Atoi(strings.SplitN(release, ".", 2)[0])
	return err == nil && major >= 23
}
