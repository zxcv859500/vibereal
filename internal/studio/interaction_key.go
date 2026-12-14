package studioapp

import (
	"errors"

	"vibereal.studio/editor/internal/gamerelease"
)

const defaultInteractionKey = gamerelease.DefaultInteractionKey

func normalizeInteractionKey(code string) (string, error) {
	if code == "" {
		return defaultInteractionKey, nil
	}
	if isInteractionKey(code) {
		return code, nil
	}
	return "", errors.New("상호작용 키는 이동·점프·다시 시작 키를 제외한 문자 또는 숫자로 지정하세요.")
}

func isInteractionKey(code string) bool {
	return gamerelease.ValidInteractionKey(code)
}
