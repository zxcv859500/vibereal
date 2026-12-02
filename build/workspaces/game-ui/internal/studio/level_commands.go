package studioapp

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// These complete phrases are available with every AI provider, including offline.
// Unrecognized prompts continue through the existing scene planner.
func (p *GameProject) levelCommand(prompt, selection string) (desktopInput, bool, error) {
	text := norm.NFC.String(strings.TrimSpace(prompt))
	if text == "포탈 연결 해제" {
		return desktopInput{Type: "portalClear", Selection: selection}, true, nil
	}
	if strings.ContainsAny(text, "\r\n") {
		return desktopInput{}, false, nil
	}
	for _, form := range []struct{ suffix, kind string }{
		{" 레벨 만들기", "levelCreate"}, {" 레벨 열기", "levelSelect"},
		{"을 시작 레벨로 지정", "levelStart"}, {"를 시작 레벨로 지정", "levelStart"},
		{" 레벨로 포탈 연결", "portalSet"},
	} {
		name, match := strings.CutSuffix(text, form.suffix)
		if !match {
			continue
		}
		name = strings.TrimSpace(name)
		if !validName(name) {
			return desktopInput{}, true, errors.New("레벨 이름은 1~80자로 입력하세요.")
		}
		var id string
		for _, l := range p.Levels {
			if strings.EqualFold(name, norm.NFC.String(l.Scene.Name)) {
				if form.kind == "levelCreate" || id != "" {
					return desktopInput{}, true, fmt.Errorf("%q 이름이 겹칩니다. 레벨 패널에서 구분할 이름을 지정하세요.", name)
				}
				id = l.ID
			}
		}
		switch {
		case form.kind == "levelCreate":
			return desktopInput{Type: form.kind, Template: "grove", Name: name}, true, nil
		case id == "":
			return desktopInput{}, true, fmt.Errorf("%q 레벨을 찾을 수 없습니다.", name)
		case form.kind == "portalSet":
			return desktopInput{Type: form.kind, Selection: selection, TargetLevelID: id}, true, nil
		default:
			return desktopInput{Type: form.kind, LevelID: id}, true, nil
		}
	}
	return desktopInput{}, false, nil
}
