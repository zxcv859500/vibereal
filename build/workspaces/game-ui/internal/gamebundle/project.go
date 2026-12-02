// Package gamebundle reads the portable project shipped with a native game.
package gamebundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

const MaxProjectBytes = 32 << 20
const footerMagic = "VIBEREAL-GAME-v1!"
const footerSize = sha256.Size + 8 + len(footerMagic)

// AppendProject adds a bounded, checksummed payload after a Windows PE image.
// Windows loads the image normally and ignores this overlay.
func AppendProject(w io.Writer, project []byte) error {
	if len(project) == 0 || len(project) > MaxProjectBytes {
		return errors.New("게임 데이터 크기를 확인하세요.")
	}
	if n, err := w.Write(project); err != nil {
		return err
	} else if n != len(project) {
		return io.ErrShortWrite
	}
	var footer [footerSize]byte
	digest := sha256.Sum256(project)
	copy(footer[:], digest[:])
	binary.LittleEndian.PutUint64(footer[sha256.Size:], uint64(len(project)))
	copy(footer[sha256.Size+8:], footerMagic)
	n, err := w.Write(footer[:])
	if err == nil && n != len(footer) {
		return io.ErrShortWrite
	}
	return err
}

// ReadExecutableProject can inspect a Windows export on any supported OS.
func ReadExecutableProject(executable string) ([]byte, error) {
	f, err := os.Open(executable)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < int64(footerSize) {
		return nil, errors.New("실행 파일에 게임 데이터가 없습니다. 편집기에서 게임을 다시 내보내세요.")
	}
	footerStart := info.Size() - int64(footerSize)
	var footer [footerSize]byte
	if _, err = f.ReadAt(footer[:], footerStart); err != nil {
		return nil, err
	}
	if string(footer[sha256.Size+8:]) != footerMagic {
		return nil, errors.New("실행 파일의 게임 데이터 형식을 확인하세요.")
	}
	length := binary.LittleEndian.Uint64(footer[sha256.Size:])
	if length == 0 || length > MaxProjectBytes || length > uint64(footerStart) {
		return nil, errors.New("실행 파일의 게임 데이터 크기를 확인하세요.")
	}
	project := make([]byte, int(length))
	if _, err = f.ReadAt(project, footerStart-int64(length)); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(project)
	if !bytes.Equal(digest[:], footer[:sha256.Size]) {
		return nil, errors.New("게임 데이터가 손상되었습니다. 게임 파일을 다시 복사하세요.")
	}
	return project, nil
}

func ReadProject(executable string) ([]byte, error) {
	if runtime.GOOS == "windows" {
		return ReadExecutableProject(executable)
	}
	f, err := os.Open(filepath.Join(filepath.Dir(executable), "..", "Resources", "game.json"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	project, err := io.ReadAll(io.LimitReader(f, MaxProjectBytes+1))
	if err == nil && (len(project) == 0 || len(project) > MaxProjectBytes) {
		err = errors.New("게임 데이터 크기를 확인하세요.")
	}
	return project, err
}
