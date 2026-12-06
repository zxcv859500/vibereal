//go:build !gameplayer

package gamebundle

import (
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"sync"
)

//go:embed assets/*
var templates embed.FS
var embeddedSavegameSupportOnce sync.Once
var embeddedSavegameSupport bool

// OpenTemplate supplies a prebuilt runtime, so exporting needs no compiler.
func OpenTemplate(target string) (io.ReadCloser, error) {
	return openTemplate(templates, target)
}

// SupportsSavegameRuntime reports whether the embedded player package set
// advertises the runtime envelope consumed by this editor build.
func SupportsSavegameRuntime() bool {
	embeddedSavegameSupportOnce.Do(func() {
		embeddedSavegameSupport = supportsSavegameRuntime(templates)
	})
	return embeddedSavegameSupport
}

func supportsSavegameRuntime(files fs.FS) bool {
	manifest, err := fs.ReadFile(files, "assets/capabilities.json")
	if err != nil {
		return false
	}
	contract, err := parseCapabilities(manifest)
	if err != nil || contract.SavegameRuntimeVersion < savegameRuntimeVersion {
		return false
	}
	for _, target := range []string{"macos-universal", "windows-amd64", "windows-arm64"} {
		template, err := openTemplate(files, target)
		if err != nil {
			return false
		}
		if err := template.Close(); err != nil {
			return false
		}
	}
	return true
}

func openTemplate(files fs.FS, target string) (io.ReadCloser, error) {
	name := ""
	switch target {
	case "macos-universal":
		name = "assets/macos-universal.zip"
	case "windows-amd64", "windows-arm64":
		name = "assets/" + target + ".exe.gz"
	default:
		return nil, fmt.Errorf("지원하지 않는 게임 배포 대상입니다 (%s).", target)
	}
	manifest, err := fs.ReadFile(files, "assets/capabilities.json")
	if err != nil {
		return nil, fmt.Errorf("게임 템플릿의 형식·통신 계약을 찾을 수 없습니다. 배포본을 다시 설치하세요: %w", err)
	}
	contract, err := parseCapabilities(manifest)
	if err != nil {
		return nil, err
	}
	raw, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	_, hashErr := io.Copy(hash, raw)
	raw.Close()
	if hashErr != nil || contract.Hashes[target] != hex.EncodeToString(hash.Sum(nil)) {
		return nil, fmt.Errorf("%s 게임 템플릿의 체크섬이 일치하지 않습니다. 배포본을 다시 설치하세요.", target)
	}
	f, err := files.Open(name)
	if err != nil {
		return nil, fmt.Errorf("%s 게임 실행 파일을 찾을 수 없습니다. 배포용 편집기를 다시 설치하세요.", target)
	}
	if target == "macos-universal" {
		return f, nil
	}
	r, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &compressedTemplate{Reader: r, source: f}, nil
}

type compressedTemplate struct {
	*gzip.Reader
	source io.Closer
}

func (t *compressedTemplate) Close() error {
	readErr := t.Reader.Close()
	sourceErr := t.source.Close()
	if readErr != nil {
		return readErr
	}
	return sourceErr
}
