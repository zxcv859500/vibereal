package studioapp

import (
	"encoding/base64"
	"runtime"
	"syscall"
	"unsafe"
)

type systemVault struct{}
type dataBlob struct {
	size uint32
	data *byte
}

var crypt32 = syscall.NewLazyDLL("crypt32.dll")
var localFree = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")

func protectBytes(data []byte, method string) ([]byte, error) {
	if len(data) == 0 {
		return nil, syscall.EINVAL
	}
	in := dataBlob{uint32(len(data)), &data[0]}
	var out dataBlob
	ok, _, err := crypt32.NewProc(method).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(data)
	if ok == 0 {
		return nil, err
	}
	defer localFree.Call(uintptr(unsafe.Pointer(out.data)))
	return append([]byte(nil), unsafe.Slice(out.data, out.size)...), nil
}
func (systemVault) save(key string) (string, error) {
	b, err := protectBytes([]byte(key), "CryptProtectData")
	return base64.StdEncoding.EncodeToString(b), err
}
func (systemVault) read(ref string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(ref)
	if err != nil {
		return "", err
	}
	b, err = protectBytes(b, "CryptUnprotectData")
	return string(b), err
}
func (systemVault) remove(string) error { return nil } // Removing the settings entry discards the encrypted blob.
