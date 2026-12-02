//go:build !gameplayer

package gamebundle

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/fstest"
)

func templateFixture(t *testing.T) (fstest.MapFS, map[string][]byte) {
	t.Helper()
	files := fstest.MapFS{}
	payloads := make(map[string][]byte)
	contract := validCapabilities()
	hashes := make(map[string]string)
	for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
		data := []byte("fixture runtime for " + target)
		payloads[target] = data
		name := target + ".zip"
		if strings.HasPrefix(target, "windows-") {
			name = target + ".exe.gz"
			var compressed bytes.Buffer
			writer := gzip.NewWriter(&compressed)
			if _, err := writer.Write(data); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			data = compressed.Bytes()
		}
		files["assets/"+name] = &fstest.MapFile{Data: data}
		hash := sha256.Sum256(data)
		hashes[target] = hex.EncodeToString(hash[:])
	}
	contract["hashes"] = hashes
	manifest, _ := json.Marshal(contract)
	files["assets/capabilities.json"] = &fstest.MapFile{Data: manifest}
	return files, payloads
}

func TestTemplateSourceContractAndChecksum(t *testing.T) {
	files, payloads := templateFixture(t)
	for target, want := range payloads {
		reader, err := openTemplate(files, target)
		if err != nil {
			t.Fatal(target, err)
		}
		got, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || !bytes.Equal(got, want) {
			t.Fatal("template decompression changed bytes", target, readErr, closeErr)
		}
	}
	for _, target := range []string{"../windows-amd64", "unknown", ""} {
		if _, err := openTemplate(files, target); err == nil {
			t.Fatal("accepted unknown target", target)
		}
	}
	for _, fault := range []string{"legacy contract", "missing contract", "corrupt runtime", "missing runtime"} {
		t.Run(fault, func(t *testing.T) {
			files, _ := templateFixture(t)
			switch fault {
			case "legacy contract":
				files["assets/capabilities.json"].Data = []byte(`{"version":1,"projectVersion":5,"meshVersion":2,"hashes":{}}`)
			case "missing contract":
				delete(files, "assets/capabilities.json")
			case "corrupt runtime":
				files["assets/windows-amd64.exe.gz"].Data = []byte("changed runtime")
			case "missing runtime":
				delete(files, "assets/windows-amd64.exe.gz")
			}
			reader, err := openTemplate(files, "windows-amd64")
			if err == nil || reader != nil {
				t.Fatal("incompatible or corrupt template opened", fault)
			}
		})
	}
}
