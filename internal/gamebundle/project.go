// Package gamebundle reads the portable project shipped with a native game.
package gamebundle

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const MaxProjectBytes = 32 << 20
const footerMagic = "VIBEREAL-GAME-v1!"
const compressedFooterMagic = "VIBEREAL-GAME-v2!"
const footerSize = sha256.Size + 8 + len(footerMagic)
const compressedFooterSize = sha256.Size + 16 + len(compressedFooterMagic)

// ProjectPayloadInfo describes the bytes stored in a native game, separately
// from the bounded uncompressed JSON returned to the player.
type ProjectPayloadInfo struct {
	StoredBytes int64
	Compression string
}

// WindowsProjectPayload is a deterministic compressed overlay when gzip saves
// space, and a legacy raw overlay otherwise.
type WindowsProjectPayload struct {
	data       []byte
	digest     [sha256.Size]byte
	rawBytes   uint64
	compressed bool
}

func PrepareWindowsProjectPayload(project []byte) (WindowsProjectPayload, error) {
	if len(project) == 0 || len(project) > MaxProjectBytes {
		return WindowsProjectPayload{}, errors.New("게임 데이터 크기를 확인하세요.")
	}
	payload := WindowsProjectPayload{digest: sha256.Sum256(project), rawBytes: uint64(len(project))}
	var compressed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if err != nil {
		return WindowsProjectPayload{}, err
	}
	writer.Header.ModTime = time.Time{}
	writer.Header.OS = 255
	if _, err := writer.Write(project); err != nil {
		_ = writer.Close()
		return WindowsProjectPayload{}, err
	}
	if err := writer.Close(); err != nil {
		return WindowsProjectPayload{}, err
	}
	// The compressed footer adds eight bytes compared with the legacy footer.
	// Keep gzip only when the complete appended overlay also gets smaller.
	if compressed.Len()+compressedFooterSize >= len(project)+footerSize {
		payload.data = bytes.Clone(project)
		return payload, nil
	}
	payload.data = compressed.Bytes()
	payload.compressed = true
	return payload, nil
}

func (p WindowsProjectPayload) StoredBytes() int64 { return int64(len(p.data)) }

func (p WindowsProjectPayload) Compression() string {
	if p.compressed {
		return "gzip"
	}
	return "none"
}

func (p WindowsProjectPayload) AppendTo(w io.Writer) error {
	if len(p.data) == 0 || p.rawBytes == 0 || p.rawBytes > MaxProjectBytes {
		return errors.New("게임 데이터 크기를 확인하세요.")
	}
	if p.compressed {
		if uint64(len(p.data)) >= p.rawBytes || uint64(len(p.data)) > MaxProjectBytes {
			return errors.New("압축된 게임 데이터 크기를 확인하세요.")
		}
		if err := writeAll(w, p.data); err != nil {
			return err
		}
		var footer [compressedFooterSize]byte
		copy(footer[:sha256.Size], p.digest[:])
		binary.LittleEndian.PutUint64(footer[sha256.Size:], p.rawBytes)
		binary.LittleEndian.PutUint64(footer[sha256.Size+8:], uint64(len(p.data)))
		copy(footer[sha256.Size+16:], compressedFooterMagic)
		return writeAll(w, footer[:])
	}
	if uint64(len(p.data)) != p.rawBytes || sha256.Sum256(p.data) != p.digest {
		return errors.New("게임 데이터 체크섬을 확인하세요.")
	}
	return appendProjectFooter(w, p.data, p.digest)
}

// AppendProject retains the legacy raw payload format for existing fixtures
// and older game files.
func AppendProject(w io.Writer, project []byte) error {
	if len(project) == 0 || len(project) > MaxProjectBytes {
		return errors.New("게임 데이터 크기를 확인하세요.")
	}
	return appendProjectFooter(w, project, sha256.Sum256(project))
}

func appendProjectFooter(w io.Writer, project []byte, digest [sha256.Size]byte) error {
	if err := writeAll(w, project); err != nil {
		return err
	}
	var footer [footerSize]byte
	copy(footer[:sha256.Size], digest[:])
	binary.LittleEndian.PutUint64(footer[sha256.Size:], uint64(len(project)))
	copy(footer[sha256.Size+8:], footerMagic)
	return writeAll(w, footer[:])
}

func writeAll(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

// ReadExecutableProject can inspect a Windows export on any supported OS.
func ReadExecutableProject(executable string) ([]byte, error) {
	project, _, err := ReadExecutableProjectWithInfo(executable)
	return project, err
}

// ReadExecutableProjectWithInfo validates a legacy raw or compressed game
// payload footer and returns the bounded uncompressed JSON plus storage data.
func ReadExecutableProjectWithInfo(executable string) ([]byte, ProjectPayloadInfo, error) {
	f, err := os.Open(executable)
	if err != nil {
		return nil, ProjectPayloadInfo{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, ProjectPayloadInfo{}, err
	}
	if info.Size() < int64(len(footerMagic)) {
		return nil, ProjectPayloadInfo{}, errors.New("실행 파일에 게임 데이터가 없습니다. 편집기에서 게임을 다시 내보내세요.")
	}
	var marker [len(footerMagic)]byte
	if _, err = f.ReadAt(marker[:], info.Size()-int64(len(marker))); err != nil {
		return nil, ProjectPayloadInfo{}, err
	}
	switch string(marker[:]) {
	case footerMagic:
		return readRawExecutableProject(f, info.Size())
	case compressedFooterMagic:
		return readCompressedExecutableProject(f, info.Size())
	default:
		return nil, ProjectPayloadInfo{}, errors.New("실행 파일의 게임 데이터 형식을 확인하세요.")
	}
}

func readRawExecutableProject(f *os.File, fileSize int64) ([]byte, ProjectPayloadInfo, error) {
	footerStart := fileSize - int64(footerSize)
	var footer [footerSize]byte
	if footerStart < 0 {
		return nil, ProjectPayloadInfo{}, errors.New("실행 파일의 게임 데이터 크기를 확인하세요.")
	}
	if _, err := f.ReadAt(footer[:], footerStart); err != nil {
		return nil, ProjectPayloadInfo{}, err
	}
	length := binary.LittleEndian.Uint64(footer[sha256.Size:])
	if length == 0 || length > MaxProjectBytes || length > uint64(footerStart) {
		return nil, ProjectPayloadInfo{}, errors.New("실행 파일의 게임 데이터 크기를 확인하세요.")
	}
	project := make([]byte, int(length))
	if _, err := f.ReadAt(project, footerStart-int64(length)); err != nil {
		return nil, ProjectPayloadInfo{}, err
	}
	digest := sha256.Sum256(project)
	if !bytes.Equal(digest[:], footer[:sha256.Size]) {
		return nil, ProjectPayloadInfo{}, errors.New("게임 데이터가 손상되었습니다. 게임 파일을 다시 복사하세요.")
	}
	return project, ProjectPayloadInfo{StoredBytes: int64(length), Compression: "none"}, nil
}

func readCompressedExecutableProject(f *os.File, fileSize int64) ([]byte, ProjectPayloadInfo, error) {
	footerStart := fileSize - int64(compressedFooterSize)
	var footer [compressedFooterSize]byte
	if footerStart < 0 {
		return nil, ProjectPayloadInfo{}, errors.New("실행 파일의 압축 게임 데이터 크기를 확인하세요.")
	}
	if _, err := f.ReadAt(footer[:], footerStart); err != nil {
		return nil, ProjectPayloadInfo{}, err
	}
	rawLength := binary.LittleEndian.Uint64(footer[sha256.Size:])
	storedLength := binary.LittleEndian.Uint64(footer[sha256.Size+8:])
	if rawLength == 0 || rawLength > MaxProjectBytes || storedLength == 0 || storedLength >= rawLength || storedLength > MaxProjectBytes || storedLength > uint64(footerStart) {
		return nil, ProjectPayloadInfo{}, errors.New("실행 파일의 압축 게임 데이터 크기를 확인하세요.")
	}
	payloadStart := footerStart - int64(storedLength)
	reader, err := gzip.NewReader(io.NewSectionReader(f, payloadStart, int64(storedLength)))
	if err != nil {
		return nil, ProjectPayloadInfo{}, errors.New("압축된 게임 데이터를 열 수 없습니다.")
	}
	project, readErr := io.ReadAll(io.LimitReader(reader, int64(rawLength)+1))
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || uint64(len(project)) != rawLength {
		return nil, ProjectPayloadInfo{}, errors.New("압축된 게임 데이터가 손상되었습니다.")
	}
	digest := sha256.Sum256(project)
	if !bytes.Equal(digest[:], footer[:sha256.Size]) {
		return nil, ProjectPayloadInfo{}, errors.New("게임 데이터 체크섬이 일치하지 않습니다.")
	}
	return project, ProjectPayloadInfo{StoredBytes: int64(storedLength), Compression: "gzip"}, nil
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
