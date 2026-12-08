package studioapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gameUIImageSource(t *testing.T, raw []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "original.png")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertGameUIImageSource(t *testing.T, path string, expected []byte) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(raw, expected) {
		t.Fatal("image command changed the original file", err)
	}
}

func TestGameUIImageImportReadReplaceRenameDeleteUndoAndReopen(t *testing.T) {
	d, _ := desktopUIFixture(t, false)
	original := bytes.Clone(d.document)
	geometry := d.geometry
	first := gameUITestPNG(t, 2, 1)
	path := gameUIImageSource(t, first)
	op := uiAuthoringOp(d, "gameUIImageImport")
	op.Path, op.Name = path, "첫 번째 이미지"
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	receipt := assertUIReceipt(t, packet, d, op)
	id, ok := receipt["imageId"].(string)
	if !ok || !strings.HasPrefix(id, "ui_image_") || len(d.project.UI.Images) != 1 || d.project.UI.ReferenceSize != (GameUIReferenceSize{1280, 720}) || d.project.UI.Screens == nil || d.geometry != geometry {
		t.Fatal("import did not initialize a stable image library", packet)
	}
	assertGameUIImageSource(t, path, first)
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.UI.Images[0] != d.project.UI.Images[0] {
		t.Fatal("import did not survive reopen", err)
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, d.document) || d.project.UI != nil || d.project.Version != 12 {
		t.Fatal("image import undo changed original project")
	}
	if err := d.handle(desktopInput{Type: "redo"}); err != nil {
		t.Fatal(err)
	}
	if d.project.UI.Images[0].ID != id {
		t.Fatal("redo regenerated the image identity")
	}

	unchanged := desktopUISnapshot(t, d)
	op = uiAuthoringOp(d, "gameUIImageGet")
	op.UIImageID = id
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(first)
	if packet["type"] != "gameUIImage" || packet["uiRequestId"] != op.UIRequestID || packet["projectRevision"] != d.projectRevision || packet["imageId"] != id || packet["name"] != "첫 번째 이미지" || packet["png"] != base64.StdEncoding.EncodeToString(first) || packet["width"] != float64(2) || packet["height"] != float64(1) || packet["sha256"] != hex.EncodeToString(hash[:]) {
		t.Fatal("read-only image response was not the original PNG and metadata")
	}
	if _, present := packet["gameUIReceipt"]; present {
		t.Fatal("read-only image response acknowledged an edit")
	}
	unchanged()

	second := gameUITestPNG(t, 3, 2)
	replacement := gameUIImageSource(t, second)
	op = uiAuthoringOp(d, "gameUIImageReplace")
	op.UIImageID, op.Path = id, replacement
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if image := d.project.UI.Images[0]; image.ID != id || image.Name != "첫 번째 이미지" || image.PNG != base64.StdEncoding.EncodeToString(second) {
		t.Fatal("replace did not preserve identity and name")
	}
	assertGameUIImageSource(t, path, first)
	assertGameUIImageSource(t, replacement, second)
	unchanged = desktopUISnapshot(t, d)
	op.BaseProjectRevision = d.projectRevision
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	unchanged()

	op = uiAuthoringOp(d, "gameUIImageRename")
	op.UIImageID, op.Name = id, "새 이름"
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if image := d.project.UI.Images[0]; image.ID != id || image.Name != op.Name || image.PNG != base64.StdEncoding.EncodeToString(second) {
		t.Fatal("rename changed image bytes or identity")
	}
	unchanged = desktopUISnapshot(t, d)
	op.BaseProjectRevision = d.projectRevision
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	unchanged()

	op = uiAuthoringOp(d, "gameUIImageDelete")
	op.UIImageID = id
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if len(d.project.UI.Images) != 0 || d.project.UI.Images == nil || d.project.Version != 13 {
		t.Fatal("delete removed or downgraded library")
	}
	if err := d.handle(desktopInput{Type: "undo"}); err != nil {
		t.Fatal(err)
	}
	loaded, err = d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.UI.Images[0].ID != id || loaded.Game.UI.Images[0].PNG != base64.StdEncoding.EncodeToString(second) {
		t.Fatal("undo/reopen lost replaced image", err)
	}
	assertGameUIImageSource(t, path, first)
	assertGameUIImageSource(t, replacement, second)
}

func TestGameUIImageUsedDeleteReportsEveryScreenAndPreservesProject(t *testing.T) {
	d, _ := desktopUIFixture(t, true)
	unchanged := desktopUISnapshot(t, d)
	op := uiAuthoringOp(d, "gameUIImageDelete")
	op.UIImageID = "logo"
	_, err := uiAuthoringPacket(t, d, op)
	if err == nil || !strings.Contains(err.Error(), "[title]") || !strings.Contains(err.Error(), "[hud]") {
		t.Fatal("used image deletion lacked both usage locations", err)
	}
	unchanged()
}

func TestGameUIImageRejectedFileAndTransactionPreserveProjectAndSource(t *testing.T) {
	for _, name := range []string{"relative", "directory", "missing", "not PNG", "empty", "oversize", "invalid name", "invalid UTF8 name", "stale", "unknown image", "disk failure", "playing"} {
		t.Run(name, func(t *testing.T) {
			d, _ := desktopUIFixture(t, true)
			raw := gameUITestPNG(t, 2, 1)
			path := gameUIImageSource(t, raw)
			op := uiAuthoringOp(d, "gameUIImageImport")
			op.Path, op.Name = path, "Image"
			unchanged := desktopUISnapshot(t, d)
			switch name {
			case "relative":
				op.Path = "image.png"
			case "directory":
				op.Path = t.TempDir()
			case "missing":
				op.Path = filepath.Join(t.TempDir(), "missing.png")
			case "not PNG":
				op.Path = gameUIImageSource(t, []byte("not PNG"))
			case "empty":
				op.Path = gameUIImageSource(t, nil)
			case "oversize":
				op.Path = gameUIImageSource(t, make([]byte, gameUIMaxImageBytes+1))
			case "invalid name":
				op.Name = "   "
			case "invalid UTF8 name":
				op.Name = string([]byte{0xff})
			case "stale":
				op.BaseProjectRevision = "stale"
			case "unknown image":
				op.Type = "gameUIImageReplace"
				op.UIImageID = "unknown"
			case "disk failure":
				d.app.dir = gameUIImageSource(t, []byte("regular file"))
			case "playing":
				d.wantPlay = true
			}
			if _, err := uiAuthoringPacket(t, d, op); err == nil {
				t.Fatal("invalid import/replace accepted")
			}
			unchanged()
			assertGameUIImageSource(t, path, raw)
		})
	}
	for _, kind := range []string{"gameUIImageGet", "gameUIImageReplace", "gameUIImageRename", "gameUIImageDelete"} {
		d, _ := desktopUIFixture(t, false)
		unchanged := desktopUISnapshot(t, d)
		op := uiAuthoringOp(d, kind)
		op.UIImageID = "missing"
		if _, err := uiAuthoringPacket(t, d, op); err == nil {
			t.Fatal("operation accepted absent library", kind)
		}
		unchanged()
	}
}

func TestGameUIImageExactFourMiBPathImportAndAggregateOverflow(t *testing.T) {
	d, _ := desktopUIFixture(t, false)
	small := gameUITestPNG(t, 2, 1)
	large := gameUITestInsertChunk(small, "vpAg", make([]byte, gameUIMaxImageBytes-len(small)-12))
	if len(large) != gameUIMaxImageBytes {
		t.Fatal("invalid boundary fixture")
	}
	path := gameUIImageSource(t, large)
	op := uiAuthoringOp(d, "gameUIImageImport")
	op.Path, op.Name = path, "4 MiB 원본"
	request, err := json.Marshal(op)
	if err != nil {
		t.Fatal("encode path-based import request:", err)
	}
	if len(request) >= desktopRequestBytes || bytes.Contains(request, large) {
		t.Fatal("4 MiB image import must send a bounded path request, not the PNG bytes")
	}
	packet, err := uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal("exact 4 MiB PNG must import through the path command", err)
	}
	receipt := assertUIReceipt(t, packet, d, op)
	id := receipt["imageId"].(string)
	decoded, err := base64.StdEncoding.Strict().DecodeString(d.project.UI.Images[0].PNG)
	if err != nil || !bytes.Equal(decoded, large) {
		t.Fatal("import changed PNG bytes", err)
	}
	if len(d.document) <= len(large) {
		t.Fatal("the project document did not retain the exact 4 MiB PNG")
	}
	assertGameUIImageSource(t, path, large)
	loaded, err := d.app.readProject()
	if err != nil || loaded.Game == nil || loaded.Game.UI.Images[0].PNG != d.project.UI.Images[0].PNG {
		t.Fatal("large image did not reopen", err)
	}
	unchanged := desktopUISnapshot(t, d)
	smallPath := gameUIImageSource(t, small)
	op = uiAuthoringOp(d, "gameUIImageImport")
	op.Path, op.Name = smallPath, "Overflow"
	if _, err := uiAuthoringPacket(t, d, op); err == nil {
		t.Fatal("aggregate compressed bytes overflow accepted")
	}
	unchanged()
	op = uiAuthoringOp(d, "gameUIImageReplace")
	op.UIImageID, op.Path = id, smallPath
	packet, err = uiAuthoringPacket(t, d, op)
	if err != nil {
		t.Fatal(err)
	}
	assertUIReceipt(t, packet, d, op)
	if image := d.project.UI.Images[0]; image.ID != id || image.Name != "4 MiB 원본" || image.PNG != base64.StdEncoding.EncodeToString(small) {
		t.Fatal("bounded replacement lost image identity")
	}
	assertGameUIImageSource(t, path, large)
	assertGameUIImageSource(t, smallPath, small)
}
