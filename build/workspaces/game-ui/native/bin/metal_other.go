//go:build !darwin

package nativebin

func MetalAvailable() bool { return false }
