package studioapp

import "errors"

const defaultInteractionKey = "KeyE"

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
	if code == "KeyW" || code == "KeyA" || code == "KeyS" || code == "KeyD" || code == "KeyR" ||
		code == "ArrowUp" || code == "ArrowDown" || code == "ArrowLeft" || code == "ArrowRight" || code == "Space" {
		return false
	}
	if len(code) == 4 && code[:3] == "Key" {
		return code[3] >= 'A' && code[3] <= 'Z'
	}
	if len(code) == 6 && code[:5] == "Digit" {
		return code[5] >= '0' && code[5] <= '9'
	}
	return false
}
