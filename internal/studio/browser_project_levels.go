package studioapp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"golang.org/x/text/unicode/norm"
)

func (a *studio) browserProjectLevelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/project/levels", func(w http.ResponseWriter, r *http.Request) {
		var raw json.RawMessage
		if !readSizedBody(w, r, &raw, projectBundleMaxBytes) {
			return
		}
		var in struct {
			Game    *GameProject `json:"game"`
			Type    string       `json:"type"`
			LevelID string       `json:"levelId"`
			Name    string       `json:"name"`
		}
		if err := json.Unmarshal(raw, &in); err != nil || in.Game == nil {
			failure(w, http.StatusBadRequest, errors.New("편집할 프로젝트를 지정하세요."))
			return
		}
		if err := browserProjectCompatibilityError(*in.Game); err != nil {
			failure(w, http.StatusUnprocessableEntity, err)
			return
		}
		if err := in.Game.validate(); err != nil {
			failure(w, http.StatusBadRequest, err)
			return
		}

		levelID := in.LevelID
		if levelID == "" {
			levelID = in.Game.ActiveLevelID
		}
		next := in.Game.editable()
		message := ""
		switch in.Type {
		case "levelDuplicate":
			var err error
			message, err = next.editLevel(desktopInput{Type: in.Type, LevelID: levelID})
			if err != nil {
				failure(w, http.StatusBadRequest, err)
				return
			}
			if strings.TrimSpace(in.Name) != "" {
				name := norm.NFC.String(strings.TrimSpace(in.Name))
				if !validName(name) {
					failure(w, http.StatusBadRequest, errors.New("레벨 이름은 1~80자로 입력하세요."))
					return
				}
				next.level(next.ActiveLevelID).Scene.Name = name
			}
		case "levelRename", "levelStart", "levelDelete":
			var err error
			message, err = next.editLevel(desktopInput{Type: in.Type, LevelID: levelID, Name: in.Name})
			if err != nil {
				failure(w, http.StatusBadRequest, err)
				return
			}
		default:
			failure(w, http.StatusBadRequest, errors.New("지원하지 않는 레벨 작업입니다."))
			return
		}
		if err := next.validate(); err != nil {
			failure(w, http.StatusBadRequest, err)
			return
		}
		document, err := next.portable()
		if err != nil {
			failure(w, http.StatusBadRequest, err)
			return
		}
		if len(document) > maxGameFileBytes {
			failure(w, http.StatusBadRequest, errors.New("게임 프로젝트 파일은 32 MiB까지 지원합니다."))
			return
		}
		reply(w, http.StatusOK, map[string]any{"game": next, "message": message})
	})
}
