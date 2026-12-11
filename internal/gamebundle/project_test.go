package gamebundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecutableProjectOverlay(t *testing.T) {
	project := []byte(`{"name":"두 섬의 관문","version":3}`)
	var out bytes.Buffer
	out.WriteString("MZ executable bytes are unchanged")
	if err := AppendProject(&out, project); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "game.exe")
	check := func(contents []byte, good bool) {
		t.Helper()
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := ReadExecutableProject(path)
		if good && (err != nil || !bytes.Equal(loaded, project)) {
			t.Fatal("portable project did not round-trip", err)
		}
		if !good && err == nil {
			t.Fatal("invalid executable overlay accepted")
		}
	}
	check(out.Bytes(), true)
	check(out.Bytes()[:out.Len()-1], false)
	check([]byte("MZ"), false)
	corrupt := bytes.Clone(out.Bytes())
	corrupt[len("MZ executable bytes are unchanged")] ^= 1
	check(corrupt, false)
	for _, size := range []uint64{0, MaxProjectBytes + 1, 1 << 63} {
		corrupt = bytes.Clone(out.Bytes())
		binary.LittleEndian.PutUint64(corrupt[len(corrupt)-len(footerMagic)-8:], size)
		check(corrupt, false)
	}
	if err := AppendProject(&out, nil); err == nil {
		t.Fatal("empty payload accepted")
	}
}

func TestCompressedWindowsProjectOverlayAndStorageInfo(t *testing.T) {
	project := []byte(`{"name":"두 섬의 관문","version":3,"notes":"` + strings.Repeat("반복되는 이야기 문장 ", 6000) + `"}`)
	prepared, err := PrepareWindowsProjectPayload(project)
	if err != nil || prepared.Compression() != "gzip" || prepared.StoredBytes()+int64(compressedFooterSize) >= int64(len(project)+footerSize) {
		t.Fatal("compressible project was not stored as gzip", prepared.Compression(), prepared.StoredBytes(), err)
	}
	var first, second bytes.Buffer
	first.WriteString("MZ Windows player fixture")
	second.WriteString("MZ Windows player fixture")
	if err := prepared.AppendTo(&first); err != nil {
		t.Fatal(err)
	}
	if err := prepared.AppendTo(&second); err != nil || !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("compressed overlay is not deterministic", err)
	}
	path := filepath.Join(t.TempDir(), "game.exe")
	if err := os.WriteFile(path, first.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, info, err := ReadExecutableProjectWithInfo(path)
	if err != nil || !bytes.Equal(loaded, project) || info.Compression != "gzip" || info.StoredBytes != prepared.StoredBytes() {
		t.Fatal("compressed project did not round-trip", info, err)
	}

	random := make([]byte, 2048)
	rng := rand.New(rand.NewSource(7))
	if _, err := rng.Read(random); err != nil {
		t.Fatal(err)
	}
	raw, err := PrepareWindowsProjectPayload(random)
	if err != nil || raw.Compression() != "none" || raw.StoredBytes() != int64(len(random)) {
		t.Fatal("incompressible project did not keep the legacy raw format", raw.Compression(), raw.StoredBytes(), err)
	}
	var legacy bytes.Buffer
	legacy.WriteString("MZ Windows player fixture")
	if err := raw.AppendTo(&legacy); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, legacy.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, info, err = ReadExecutableProjectWithInfo(path)
	if err != nil || !bytes.Equal(loaded, random) || info.Compression != "none" || info.StoredBytes != int64(len(random)) {
		t.Fatal("raw fallback did not round-trip", info, err)
	}
}

func TestCompressedWindowsProjectOverlayRejectsInvalidSizesAndBytes(t *testing.T) {
	project := []byte(`{"items":"` + strings.Repeat("x", 4096) + `"}`)
	prepared, err := PrepareWindowsProjectPayload(project)
	if err != nil || prepared.Compression() != "gzip" {
		t.Fatal("test project should compress", err)
	}
	var out bytes.Buffer
	out.WriteString("MZ")
	if err := prepared.AppendTo(&out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "game.exe")
	write := func(raw []byte) error { return os.WriteFile(path, raw, 0600) }
	checkRejected := func(raw []byte) {
		t.Helper()
		if err := write(raw); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadExecutableProject(path); err == nil {
			t.Fatal("invalid compressed project overlay was accepted")
		}
	}
	valid := bytes.Clone(out.Bytes())
	checkRejected(valid[:len(valid)-1])
	corruptPayload := bytes.Clone(valid)
	corruptPayload[len("MZ")] ^= 0xff
	checkRejected(corruptPayload)
	corruptDigest := bytes.Clone(valid)
	corruptDigest[len(corruptDigest)-compressedFooterSize] ^= 0xff
	checkRejected(corruptDigest)
	wrongRawLength := bytes.Clone(valid)
	binary.LittleEndian.PutUint64(wrongRawLength[len(wrongRawLength)-compressedFooterSize+sha256.Size:], uint64(len(project)+1))
	checkRejected(wrongRawLength)
	shortRawLength := bytes.Clone(valid)
	binary.LittleEndian.PutUint64(shortRawLength[len(shortRawLength)-compressedFooterSize+sha256.Size:], uint64(len(project)-1))
	checkRejected(shortRawLength)
	for _, offset := range []int{sha256.Size, sha256.Size + 8} {
		corruptFooter := bytes.Clone(valid)
		binary.LittleEndian.PutUint64(corruptFooter[len(corruptFooter)-compressedFooterSize+offset:], uint64(MaxProjectBytes)+1)
		checkRejected(corruptFooter)
	}
}
