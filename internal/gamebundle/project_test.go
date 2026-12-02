package gamebundle

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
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
