//go:build !gameplayer

package gamebundle

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
	"testing/fstest"
)

func templateFixture(t *testing.T) (fstest.MapFS, map[string][]byte) {
	t.Helper()
	files := fstest.MapFS{}
	payloads := make(map[string][]byte)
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
	manifest, err := CreateCapabilities(hashes)
	if err != nil {
		t.Fatal(err)
	}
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

func TestSavegameRuntimeRequiresCurrentEmbeddedContract(t *testing.T) {
	current, _ := templateFixture(t)
	if !supportsSavegameRuntime(current) {
		t.Fatal("current producer contract did not advertise savegame runtime support")
	}
	corrupt, _ := templateFixture(t)
	corrupt["assets/windows-arm64.exe.gz"].Data = []byte("corrupt artifact")
	if supportsSavegameRuntime(corrupt) {
		t.Fatal("incorrectly hashed player binary was treated as savegame-capable")
	}
	old, _ := templateFixture(t)
	oldManifest, err := CreateCapabilities(map[string]string{
		"macos-universal": strings.Repeat("a", 64),
		"windows-amd64":   strings.Repeat("b", 64),
		"windows-arm64":   strings.Repeat("c", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	oldManifest = bytes.Replace(oldManifest, []byte(`"version": 6`), []byte(`"version": 4`), 1)
	oldManifest = bytes.Replace(oldManifest, []byte(`,
  "savegameRuntimeVersion": 1`), nil, 1)
	oldManifest = bytes.Replace(oldManifest, []byte(`,
  "windowsProjectCompressionVersion": 1`), nil, 1)
	old["assets/capabilities.json"].Data = oldManifest
	if supportsSavegameRuntime(old) {
		t.Fatal("previous template contract was treated as savegame-capable")
	}
}
