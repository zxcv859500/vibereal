package studioapp

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func decodeProjectDirectory(directory string) ([]byte, error) {
	files, err := readProjectDirectoryFiles(directory)
	if err != nil {
		return nil, err
	}
	return decodeProjectBundleFiles(files)
}

func readProjectDirectoryFiles(directory string) (map[string][]byte, error) {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, errors.New("프로젝트 폴더를 확인하세요.")
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	files := make(map[string][]byte)
	var total int64
	readFile := func(name string, entry os.DirEntry) error {
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("프로젝트 폴더에 심볼릭 링크가 있습니다.")
		}
		entryInfo, err := entry.Info()
		if err != nil || !entryInfo.Mode().IsRegular() {
			return errors.New("프로젝트 폴더에는 일반 파일만 넣을 수 있습니다.")
		}
		if entryInfo.Size() > maxGameFileBytes || total+entryInfo.Size() > projectBundleMaxBytes {
			return errors.New("프로젝트 폴더의 파일 크기가 한도를 넘습니다.")
		}
		file, err := root.Open(name)
		if err != nil {
			return err
		}
		openedInfo, statErr := file.Stat()
		data, readErr := io.ReadAll(io.LimitReader(file, int64(maxGameFileBytes)+1))
		closeErr := file.Close()
		if statErr != nil || !openedInfo.Mode().IsRegular() || readErr != nil || closeErr != nil || len(data) > maxGameFileBytes || int64(len(data)) != entryInfo.Size() {
			return errors.New("프로젝트 폴더의 파일이 손상되었거나 크기가 너무 큽니다.")
		}
		total += int64(len(data))
		files[name] = data
		if len(files) > projectBundleMaxFiles {
			return errors.New("프로젝트 폴더 파일 수가 한도를 넘습니다.")
		}
		return nil
	}
	readEntries := func(name string) ([]os.DirEntry, error) {
		folder, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		defer folder.Close()
		return folder.ReadDir(-1)
	}
	readTree := func(prefix string, allowNested bool) error {
		var walk func(string) error
		walk = func(relative string) error {
			entries, err := readEntries(relative)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				name := filepath.ToSlash(filepath.Join(relative, entry.Name()))
				if entry.Type()&os.ModeSymlink != 0 {
					return errors.New("프로젝트 폴더에 심볼릭 링크가 있습니다.")
				}
				if entry.IsDir() {
					if !allowNested || len(strings.Split(name, "/")) > projectAssetBundleFolderMaxDepth+1 {
						return errors.New("프로젝트 폴더의 하위 디렉터리 깊이를 확인하세요.")
					}
					if err := walk(name); err != nil {
						return err
					}
					continue
				}
				if err := readFile(name, entry); err != nil {
					return err
				}
			}
			return nil
		}
		return walk(prefix)
	}

	entries, err := readEntries(".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		switch name {
		case "manifest.json":
			if entry.IsDir() {
				return nil, errors.New("프로젝트 폴더의 manifest.json이 파일이 아닙니다.")
			}
			if err := readFile(name, entry); err != nil {
				return nil, err
			}
		case "levels", "assets", "sources":
			if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
				return nil, errors.New("프로젝트 폴더의 레벨·에셋 디렉터리를 확인하세요.")
			}
			if err := readTree(name, name != "levels"); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("프로젝트 폴더의 설명되지 않은 파일 또는 디렉터리 %q를 확인하세요.", name)
		}
	}
	return files, nil
}

func projectDirectoryFingerprint(files map[string][]byte) [32]byte {
	hasher := sha256.New()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var size [8]byte
	for _, name := range names {
		_, _ = hasher.Write([]byte(name))
		_, _ = hasher.Write([]byte{0})
		binary.BigEndian.PutUint64(size[:], uint64(len(files[name])))
		_, _ = hasher.Write(size[:])
		_, _ = hasher.Write(files[name])
	}
	var fingerprint [32]byte
	copy(fingerprint[:], hasher.Sum(nil))
	return fingerprint
}

func writeProjectDirectory(directory string, raw []byte) error {
	return writeProjectDirectoryWithSnapshot(directory, raw, [32]byte{})
}

func writeProjectDirectoryWithSnapshot(directory string, raw []byte, expectedSnapshot [32]byte) error {
	return writeProjectDirectoryWithSnapshotAfterBackupRename(directory, raw, expectedSnapshot, nil)
}

func writeProjectDirectoryWithSnapshotAfterBackupRename(directory string, raw []byte, expectedSnapshot [32]byte, afterBackupRename func(string) error) error {
	files, err := encodeProjectBundleFiles(raw)
	if err != nil {
		return err
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	absolute = filepath.Clean(absolute)
	base := filepath.Base(absolute)
	if base == "." || base == string(filepath.Separator) || absolute == filepath.Dir(absolute) {
		return errors.New("프로젝트 폴더 위치를 확인하세요.")
	}
	parent := filepath.Dir(absolute)
	parentInfo, err := os.Stat(parent)
	if err != nil || !parentInfo.IsDir() {
		return errors.New("프로젝트를 저장할 상위 폴더가 없습니다.")
	}

	var replaceExisting bool
	var replacementSnapshot [32]byte
	var hasReplacementSnapshot bool
	if existing, err := os.Lstat(absolute); err == nil {
		if existing.Mode()&os.ModeSymlink != 0 || !existing.IsDir() {
			return errors.New("저장 위치가 프로젝트 폴더가 아닙니다.")
		}
		entries, readErr := os.ReadDir(absolute)
		if readErr != nil {
			return readErr
		}
		existingFiles, snapshotErr := readProjectDirectoryFiles(absolute)
		if snapshotErr != nil {
			if expectedSnapshot != [32]byte{} {
				return errors.New("기존 프로젝트 폴더가 열 때와 달라 덮어쓰지 않았습니다. 다시 열어 최신 파일을 확인하세요.")
			}
			return errors.New("기존 폴더가 비어 있거나 유효한 Vibereal 프로젝트인지 확인하세요. 다른 파일은 덮어쓰지 않았습니다.")
		}
		if expectedSnapshot != [32]byte{} {
			if projectDirectoryFingerprint(existingFiles) != expectedSnapshot {
				return errors.New("기존 프로젝트 폴더가 열 때와 달라 덮어쓰지 않았습니다. 다시 열어 최신 파일을 확인하세요.")
			}
		} else if len(entries) != 0 {
			if _, readErr := decodeProjectBundleFiles(existingFiles); readErr != nil {
				return errors.New("기존 폴더가 비어 있거나 유효한 Vibereal 프로젝트인지 확인하세요. 다른 파일은 덮어쓰지 않았습니다.")
			}
		}
		replacementSnapshot = projectDirectoryFingerprint(existingFiles)
		hasReplacementSnapshot = true
		replaceExisting = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	stage, err := os.MkdirTemp(parent, "."+base+".pending-*")
	if err != nil {
		return err
	}
	stageReady := false
	defer func() {
		if !stageReady {
			_ = os.RemoveAll(stage)
		}
	}()
	for _, file := range files {
		filename := filepath.Join(stage, filepath.FromSlash(file.name))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			return err
		}
		output, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, writeErr := output.Write(file.data)
		if writeErr == nil {
			writeErr = output.Sync()
		}
		closeErr := output.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
	}

	var backup string
	if replaceExisting {
		backup, err = os.MkdirTemp(parent, "."+base+".backup-*")
		if err != nil {
			return err
		}
		if err = os.Remove(backup); err != nil {
			return err
		}
		if err = os.Rename(absolute, backup); err != nil {
			return err
		}
		if afterBackupRename != nil {
			if hookErr := afterBackupRename(backup); hookErr != nil {
				return restoreProjectDirectoryAfterAbort(backup, absolute, hookErr)
			}
		}
		if hasReplacementSnapshot {
			backupFiles, snapshotErr := readProjectDirectoryFiles(backup)
			if snapshotErr != nil || projectDirectoryFingerprint(backupFiles) != replacementSnapshot {
				cause := errors.New("기존 프로젝트 폴더가 열 때와 달라 덮어쓰지 않았습니다. 다시 열어 최신 파일을 확인하세요.")
				return restoreProjectDirectoryAfterAbort(backup, absolute, cause)
			}
		}
	}
	if err = os.Rename(stage, absolute); err != nil {
		if backup != "" {
			if rollbackErr := os.Rename(backup, absolute); rollbackErr != nil {
				return fmt.Errorf("새 프로젝트 폴더를 설치하지 못했고 기존 폴더 복구도 실패했습니다: %w (복구 위치: %s)", err, backup)
			}
		}
		return err
	}
	stageReady = true
	if backup != "" {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("프로젝트는 저장했지만 이전 폴더를 정리하지 못했습니다: %w", err)
		}
	}
	return nil
}

func restoreProjectDirectoryAfterAbort(backup, absolute string, cause error) error {
	if _, err := os.Lstat(absolute); errors.Is(err, os.ErrNotExist) {
		if restoreErr := os.Rename(backup, absolute); restoreErr == nil {
			return fmt.Errorf("%w 기존 폴더를 원래 위치에 복구했습니다.", cause)
		} else {
			return fmt.Errorf("%w 기존 폴더는 %s에 보존했지만 원래 위치로 복구하지 못했습니다: %v", cause, backup, restoreErr)
		}
	}
	return fmt.Errorf("%w 기존 폴더는 %s에 보존했습니다. 원래 위치가 다시 만들어져 자동 복구하지 못했습니다.", cause, backup)
}
