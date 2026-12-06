package studioapp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
)

// A native file chooser sends a path instead of base64 through the 3 MiB
// command pipe. Only the bounded read result is incorporated into the project;
// the source is opened read-only and no source path is persisted or returned.
func readGameUIImage(path string) (string, error) {
	if !utf8.ValidString(path) || !filepath.IsAbs(path) {
		return "", errors.New("게임 UI 이미지에는 절대 파일 경로가 필요합니다.")
	}
	before, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !before.Mode().IsRegular() {
		return "", errors.New("게임 UI 이미지는 링크가 아닌 일반 PNG 파일이어야 합니다.")
	}
	if before.Size() < 1 || before.Size() > gameUIMaxImageBytes {
		return "", errors.New("게임 UI PNG 원본 파일은 1바이트~4 MiB까지입니다.")
	}
	f, err := openGameUIImageFile(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return "", errors.New("이미지 파일이 선택 후 변경되었습니다. 파일을 다시 선택하세요.")
	}
	raw, err := io.ReadAll(io.LimitReader(f, gameUIMaxImageBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) > gameUIMaxImageBytes {
		return "", errors.New("게임 UI PNG 원본 파일은 4 MiB까지입니다.")
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	if _, err := inspectGameUIPNG(encoded); err != nil {
		return "", err
	}
	return encoded, nil
}

func editGameUIImage(next *GameProject, op desktopInput) (string, error) {
	if op.Type == "gameUIImageImport" {
		if !utf8.ValidString(op.Name) || !validName(op.Name) {
			return "", errors.New("게임 UI 이미지 이름은 공백이 아닌 1~80자여야 합니다.")
		}
		png, err := readGameUIImage(op.Path)
		if err != nil {
			return "", err
		}
		if next.UI == nil {
			next.UI = newGameUILibrary(GameUIReferenceSize{1280, 720})
		}
		id := "ui_image_" + rand.Text()
		for slices.ContainsFunc(next.UI.Images, func(image GameUIImage) bool { return image.ID == id }) {
			id = "ui_image_" + rand.Text()
		}
		next.UI.Images = append(next.UI.Images, GameUIImage{ID: id, Name: op.Name, PNG: png})
		return id, nil
	}
	if next.UI == nil || !enginewire.ValidID(op.UIImageID) {
		return "", errors.New("편집할 게임 UI 이미지를 선택하세요.")
	}
	index := slices.IndexFunc(next.UI.Images, func(image GameUIImage) bool { return image.ID == op.UIImageID })
	if index < 0 {
		return "", errors.New("편집할 게임 UI 이미지를 찾을 수 없습니다.")
	}
	switch op.Type {
	case "gameUIImageReplace":
		png, err := readGameUIImage(op.Path)
		if err != nil {
			return "", err
		}
		next.UI.Images[index].PNG = png
	case "gameUIImageRename":
		if !utf8.ValidString(op.Name) || !validName(op.Name) {
			return "", errors.New("게임 UI 이미지 이름은 공백이 아닌 1~80자여야 합니다.")
		}
		next.UI.Images[index].Name = op.Name
	case "gameUIImageDelete":
		usage := []string{}
		count := 0
		for _, screen := range next.UI.Screens {
			for _, node := range screen.Nodes {
				if node.Type == "image" && node.ImageID == op.UIImageID {
					count++
					if len(usage) < 4 {
						usage = append(usage, fmt.Sprintf("%s [%s] / %s [%s]", screen.Name, screen.ID, node.Name, node.ID))
					}
				}
			}
		}
		if count > 0 {
			suffix := ""
			if count > len(usage) {
				suffix = fmt.Sprintf(" 외 %d곳", count-len(usage))
			}
			return "", fmt.Errorf("게임 UI 이미지가 %d곳에서 사용 중입니다: %s%s", count, strings.Join(usage, "; "), suffix)
		}
		next.UI.Images = append(next.UI.Images[:index], next.UI.Images[index+1:]...)
	default:
		return "", errors.New("지원하지 않는 게임 UI 이미지 편집입니다.")
	}
	return op.UIImageID, nil
}

func (d *desktop) getGameUIImage(op desktopInput) error {
	if d.project.UI == nil || !enginewire.ValidID(op.UIImageID) {
		return errors.New("가져올 게임 UI 이미지를 선택하세요.")
	}
	index := slices.IndexFunc(d.project.UI.Images, func(image GameUIImage) bool { return image.ID == op.UIImageID })
	if index < 0 {
		return errors.New("게임 UI 이미지를 찾을 수 없습니다.")
	}
	image := d.project.UI.Images[index]
	info, err := inspectGameUIPNG(image.PNG)
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(image.PNG)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(raw)
	d.send(fields{"type": "gameUIImage", "uiRequestId": op.UIRequestID, "projectRevision": d.projectRevision, "imageId": image.ID, "name": image.Name, "png": image.PNG, "width": info.Width, "height": info.Height, "sha256": hex.EncodeToString(hash[:])})
	return nil
}
