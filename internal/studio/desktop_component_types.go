package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

func validateComponentTypeCommandPacket(raw []byte, kind string) error {
	if kind != "componentTypesSet" && kind != "componentsSet" {
		return nil
	}
	if err := validateGameUIUnicode(raw); err != nil {
		return err
	}
	if kind == "componentTypesSet" {
		var request struct {
			Type                string          `json:"type"`
			IPC                 desktopMetadata `json:"ipc"`
			BaseProjectRevision string          `json:"baseProjectRevision"`
			ComponentTypesJSON  string          `json:"componentTypesJSON"`
		}
		return decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "componentTypesJSON")
	}
	var request struct {
		Type                string          `json:"type"`
		IPC                 desktopMetadata `json:"ipc"`
		BaseProjectRevision string          `json:"baseProjectRevision"`
		Selection           string          `json:"selection"`
		ComponentsJSON      string          `json:"componentsJSON"`
	}
	return decodeRequired(raw, &request, "type", "ipc", "baseProjectRevision", "selection", "componentsJSON")
}

func (d *desktop) setComponentTypes(op desktopInput) error {
	if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 사용자 컴포넌트 초안을 보관하고 최신 수정 번호로 다시 적용하세요.")
	}
	raw := []byte(op.ComponentTypesJSON)
	if len(raw) == 0 || len(raw) > maxComponentTypeRegistryBytes || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return errors.New("사용자 컴포넌트 정의는 JSON 배열이며 UTF-8 1 MiB 이하여야 합니다.")
	}
	if err := validateJSONKeysAny(raw); err != nil {
		return fmt.Errorf("사용자 컴포넌트 정의 JSON: %w", err)
	}
	var definitions []ComponentTypeDefinition
	if err := json.Unmarshal(raw, &definitions); err != nil {
		return fmt.Errorf("사용자 컴포넌트 정의 JSON: %w", err)
	}
	if definitions == nil {
		return errors.New("사용자 컴포넌트 정의는 null이 아닌 배열이어야 합니다.")
	}
	projectVersion := max(d.project.Version, gameComponentTypesVersion)
	if err := validateComponentTypeDefinitionsForVersion(definitions, projectVersion); err != nil {
		return err
	}
	next := d.project.editable()
	next.Version = projectVersion
	next.ComponentTypes = cloneComponentTypes(definitions)
	next.promoteVersion()
	if err := next.validate(); err != nil {
		return err
	}
	doc, err := next.portable()
	if err != nil {
		return err
	}
	if bytes.Equal(doc, d.document) {
		d.state("사용자 컴포넌트 변경 사항이 없습니다.")
		return nil
	}
	return d.commit(next, "사용자 컴포넌트 정의를 저장했습니다.", "componentTypesSet")
}

func validateJSONKeysAny(raw []byte) error {
	if !json.Valid(raw) {
		return errors.New("JSON 형식 또는 중첩 깊이를 확인하세요.")
	}
	wrapped := make([]byte, 0, len(raw)+10)
	wrapped = append(wrapped, `{"value":`...)
	wrapped = append(wrapped, raw...)
	wrapped = append(wrapped, '}')
	return validateSavegameContentKeys(wrapped)
}

func (d *desktop) setComponents(op desktopInput) error {
	if op.BaseProjectRevision == "" || op.BaseProjectRevision != d.projectRevision {
		return errors.New("프로젝트가 변경되었습니다. 컴포넌트 초안을 보관하고 최신 수정 번호로 다시 적용하세요.")
	}
	if !idPattern.MatchString(op.Selection) {
		return errors.New("컴포넌트를 적용할 엔티티를 선택하세요.")
	}
	raw := []byte(op.ComponentsJSON)
	if len(raw) == 0 || len(raw) > maxCustomComponentBytesPerObject+(256<<10) || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return errors.New("컴포넌트 정의는 JSON 객체여야 합니다.")
	}
	if err := validateJSONKeysAny(raw); err != nil {
		return fmt.Errorf("컴포넌트 JSON: %w", err)
	}
	var components Components
	if err := json.Unmarshal(raw, &components); err != nil {
		return fmt.Errorf("컴포넌트 JSON: %w", err)
	}
	var scene Scene
	if err := json.Unmarshal(d.scene, &scene); err != nil {
		return err
	}
	for i := range scene.Objects {
		object := &scene.Objects[i]
		if object.ID != op.Selection {
			continue
		}
		if object.Type != "entity" {
			return errors.New("컴포넌트는 일반 엔티티에만 적용할 수 있습니다.")
		}
		object.Components = cloneComponents(&components)
		return d.editObject(desktopInput{Type: "update", Object: object})
	}
	return errors.New("컴포넌트를 적용할 엔티티를 찾을 수 없습니다.")
}

func (d *desktop) componentTypeNotice(raw []byte, message string) {
	d.send(fields{"type": "notice", "message": message})
}
