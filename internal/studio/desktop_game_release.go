package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gamerelease"
)

type gameReleaseReceipt struct {
	RequestID       string `json:"requestId"`
	ProjectRevision string `json:"projectRevision"`
	Type            string `json:"type"`
}

func isGameReleaseCommand(kind string) bool {
	return kind == "projectReleaseSet" || kind == "projectReleaseReset"
}

func (p GameProject) gameReleaseState() fields {
	effective := gamerelease.Effective(p.Release, p.Name)
	title := ""
	if p.Release != nil {
		title = p.Release.Title
	}
	icon := fields{"present": false, "width": 0, "height": 0, "bytes": 0, "sha256": ""}
	if effective.Icon != nil {
		if info, err := gamerelease.InspectIcon(effective.Icon.PNG); err == nil {
			icon = fields{"present": true, "width": info.Width, "height": info.Height, "bytes": info.Bytes, "sha256": info.SHA256}
		}
	}
	return fields{
		"configured": p.Release != nil && !gamerelease.IsDefault(p.Release),
		"title":      title, "effectiveTitle": effective.Title,
		"versionString": effective.VersionString, "build": effective.Build,
		"windowPreset": effective.WindowPreset, "windowMode": effective.WindowMode,
		"graphicsQuality": effective.GraphicsQuality, "interactionKey": effective.InteractionKey,
		"saveLocation": effective.SaveLocation, "icon": icon,
		"support": fields{
			"fileFormat": gameReleaseFileVersion, "settingsVersion": gamerelease.MetadataVersion,
			"maxTitleRunes": gamerelease.MaxTitleRunes, "maxVersionComponent": 65535,
			"minBuild": 1, "maxBuild": gamerelease.MaxBuild,
			"maxIconBytes": gamerelease.MaxIconBytes,
			"minIconSize":  gamerelease.MinIconSize, "maxIconSize": gamerelease.MaxIconSize,
		},
	}
}

func validateGameReleaseCommandPacket(raw []byte, kind string) error {
	if !isGameReleaseCommand(kind) {
		return nil
	}
	if err := validateGameUIUnicode(raw); err != nil {
		return fmt.Errorf("출시 설정 요청의 문자열을 확인하세요: %w", err)
	}
	if kind == "projectReleaseReset" {
		var request struct {
			Type                string          `json:"type"`
			IPC                 desktopMetadata `json:"ipc"`
			BaseProjectRevision string          `json:"baseProjectRevision"`
			ReleaseRequestID    string          `json:"releaseRequestId"`
		}
		return decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "releaseRequestId")
	}
	var request struct {
		Type                string          `json:"type"`
		IPC                 desktopMetadata `json:"ipc"`
		BaseProjectRevision string          `json:"baseProjectRevision"`
		ReleaseRequestID    string          `json:"releaseRequestId"`
		Title               string          `json:"title"`
		VersionString       string          `json:"versionString"`
		Build               int             `json:"build"`
		WindowPreset        int             `json:"windowPreset"`
		WindowMode          int             `json:"windowMode"`
		GraphicsQuality     int             `json:"graphicsQuality"`
		InteractionKey      string          `json:"interactionKey"`
		SaveLocation        string          `json:"saveLocation"`
		IconAction          string          `json:"iconAction"`
		IconPath            string          `json:"iconPath"`
	}
	if err := decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "releaseRequestId", "title", "versionString", "build", "windowPreset", "windowMode", "graphicsQuality", "interactionKey", "saveLocation", "iconAction"); err != nil {
		return err
	}
	props, err := objectFields(raw)
	if err != nil {
		return err
	}
	_, hasPath := props["iconPath"]
	if request.IconAction == "import" {
		if !hasPath || request.IconPath == "" {
			return errors.New("아이콘 가져오기에는 iconPath가 필요합니다.")
		}
	} else if hasPath {
		return errors.New("iconPath는 아이콘 가져오기에만 보낼 수 있습니다.")
	}
	if request.IconAction != "keep" && request.IconAction != "remove" && request.IconAction != "import" {
		return errors.New("아이콘 작업은 keep, remove 또는 import여야 합니다.")
	}
	return gamerelease.Validate(&gamerelease.Settings{Version: gamerelease.MetadataVersion, Title: request.Title, VersionString: request.VersionString, Build: request.Build, WindowPreset: request.WindowPreset, WindowMode: request.WindowMode, GraphicsQuality: request.GraphicsQuality, InteractionKey: request.InteractionKey, SaveLocation: gamerelease.SaveLocation(request.SaveLocation)})
}

func (d *desktop) setGameRelease(op desktopInput) error {
	if !isGameReleaseCommand(op.Type) || !enginewire.ValidID(op.ReleaseRequestID) || op.BaseProjectRevision == "" {
		return errors.New("출시 설정 요청 번호와 프로젝트 수정 번호가 필요합니다.")
	}
	if op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 출시 설정 초안을 보관하고 최신 내용을 다시 확인하세요.")
	}
	if d.app.game != nil {
		return errors.New("배포 게임에서는 출시 설정을 변경할 수 없습니다.")
	}
	if d.run != "" || d.wantPlay {
		return errors.New("플레이를 중지한 뒤 출시 설정을 변경하세요.")
	}
	next := d.project.editable()
	if op.Type == "projectReleaseReset" {
		next.Release = nil
	} else {
		if op.ReleaseBuild == nil {
			return errors.New("출시 빌드 번호가 필요합니다.")
		}
		windowPreset := 0
		windowMode := 0
		graphicsQuality := 0
		interactionKey := gamerelease.DefaultInteractionKey
		saveLocation := gamerelease.DefaultSaveLocation
		if next.Release != nil {
			windowPreset = next.Release.WindowPreset
			windowMode = next.Release.WindowMode
			graphicsQuality = next.Release.GraphicsQuality
			if next.Release.InteractionKey != "" {
				interactionKey = next.Release.InteractionKey
			}
			if next.Release.SaveLocation != "" {
				saveLocation = next.Release.SaveLocation
			}
		}
		if op.ReleaseWindowPreset != nil {
			windowPreset = *op.ReleaseWindowPreset
		}
		if op.ReleaseWindowMode != nil {
			windowMode = *op.ReleaseWindowMode
		}
		if op.ReleaseGraphicsQuality != nil {
			graphicsQuality = *op.ReleaseGraphicsQuality
		}
		if op.ReleaseInteractionKey != nil {
			interactionKey = *op.ReleaseInteractionKey
		}
		if op.ReleaseSaveLocation != "" {
			saveLocation = gamerelease.SaveLocation(op.ReleaseSaveLocation)
		}
		settingsVersion := gamerelease.MetadataVersion
		interactionKeyUnchanged := next.Release != nil && interactionKey == gamerelease.Effective(next.Release, next.Name).InteractionKey
		if next.Release != nil && next.Release.Version < gamerelease.SaveLocationMetadataVersion && interactionKeyUnchanged && saveLocation == gamerelease.DefaultSaveLocation &&
			op.ReleaseTitle == next.Release.Title && op.ReleaseVersionString == next.Release.VersionString && *op.ReleaseBuild == next.Release.Build &&
			windowPreset == next.Release.WindowPreset && windowMode == next.Release.WindowMode && graphicsQuality == next.Release.GraphicsQuality && op.ReleaseIconAction == "keep" {
			settingsVersion = next.Release.Version
		}
		persistedInteractionKey := interactionKey
		if settingsVersion < gamerelease.InteractionKeyMetadataVersion {
			// Preserve unchanged legacy metadata without encoding the v4 field.
			// Effective() supplies KeyE only in detached state/export snapshots.
			persistedInteractionKey = ""
		}
		persistedSaveLocation := saveLocation
		if settingsVersion < gamerelease.SaveLocationMetadataVersion {
			persistedSaveLocation = ""
		}
		settings := &gamerelease.Settings{Version: settingsVersion, Title: op.ReleaseTitle, VersionString: op.ReleaseVersionString, Build: *op.ReleaseBuild, WindowPreset: windowPreset, WindowMode: windowMode, GraphicsQuality: graphicsQuality, InteractionKey: persistedInteractionKey, SaveLocation: persistedSaveLocation}
		if err := gamerelease.Validate(settings); err != nil {
			return err
		}
		if op.ReleaseIconAction != "import" && op.ReleaseIconPath != "" {
			return errors.New("아이콘 파일 경로는 가져오기에만 지정하세요.")
		}
		switch op.ReleaseIconAction {
		case "keep":
			if previous := gamerelease.Clone(next.Release); previous != nil {
				settings.Icon = previous.Icon
			}
		case "remove":
		case "import":
			png, err := readGameReleaseIcon(op.ReleaseIconPath)
			if err != nil {
				return err
			}
			settings.Icon = &gamerelease.Icon{PNG: png}
		default:
			return errors.New("아이콘 작업은 keep, remove 또는 import여야 합니다.")
		}
		next.Release = settings
		if gamerelease.IsDefault(settings) {
			next.Release = nil
		}
	}
	next.promoteVersion()
	if err := next.validate(); err != nil {
		return err
	}
	raw, err := next.portable()
	if err != nil {
		return err
	}
	d.releaseReceipt = &gameReleaseReceipt{RequestID: op.ReleaseRequestID, Type: op.Type}
	defer func() { d.releaseReceipt = nil }()
	if bytes.Equal(raw, d.document) {
		d.state("출시 설정 변경 사항이 없습니다.")
		return nil
	}
	return d.commit(next, "게임 출시 설정을 저장했습니다.", op.Type)
}

// Keep selected paths only in the native draft/command. Store the bounded PNG
// snapshot, never a path or link, and never mutate the caller's source file.
func readGameReleaseIcon(path string) (string, error) {
	if !utf8.ValidString(path) || !filepath.IsAbs(path) {
		return "", errors.New("출시 아이콘에는 절대 PNG 파일 경로가 필요합니다.")
	}
	before, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > gamerelease.MaxIconBytes {
		return "", errors.New("출시 아이콘은 링크가 아닌 1바이트~4 MiB의 일반 PNG 파일이어야 합니다.")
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
		return "", errors.New("출시 아이콘 파일이 선택 후 변경되었습니다. 다시 선택하세요.")
	}
	raw, err := io.ReadAll(io.LimitReader(f, gamerelease.MaxIconBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) > gamerelease.MaxIconBytes {
		return "", errors.New("출시 아이콘 원본 파일은 4 MiB까지 지원합니다.")
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	if _, err := gamerelease.InspectIcon(encoded); err != nil {
		return "", err
	}
	return encoded, nil
}

func (d *desktop) gameReleaseNotice(raw []byte, message string) {
	notice := fields{"type": "notice", "message": message}
	if props, err := objectFields(raw); err == nil {
		var id string
		if json.Unmarshal(props["releaseRequestId"], &id) == nil && enginewire.ValidID(id) {
			notice["releaseRequestId"] = id
		}
	}
	d.send(notice)
}
