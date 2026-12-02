package enginechild

import (
	"encoding/base64"
	"github.com/dop251/goja"
)

// Supported desktop architectures use little-endian IEEE-754 floats.
func bindMeshEncoder(vm *goja.Runtime) {
	vm.Set("encodeVertices", func(a *goja.Object) string {
		buf := a.Get("buffer").Export().(goja.ArrayBuffer).Bytes()
		off := a.Get("byteOffset").ToInteger()
		n := a.Get("byteLength").ToInteger()
		return base64.StdEncoding.EncodeToString(buf[off : off+n])
	})
}
