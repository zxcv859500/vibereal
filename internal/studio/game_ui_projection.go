package studioapp

import (
	"context"
	"encoding/json"
	"errors"

	"vibereal.studio/editor/internal/enginewire"
)

// projectGameUI is an editor-preview boundary, not a gameplay tick. It keeps
// the single layout implementation in a supervised engine-job process. No
// project/UI bytes are changed and no renderer or gameplay phase is started.
func (a *studio) projectGameUI(ctx context.Context, p GameProject, screenID string, width, height float64, variables map[string]json.RawMessage) (enginewire.GameUIProjection, error) {
	var empty enginewire.GameUIProjection
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if p.UI == nil {
		return empty, errors.New("미리 볼 게임 UI 화면이 없습니다.")
	}
	if err := p.validate(); err != nil {
		return empty, err
	}
	found := false
	for _, screen := range p.UI.Screens {
		if screen.ID == screenID {
			found = true
			break
		}
	}
	if !found {
		return empty, errors.New("미리 볼 게임 UI 화면을 찾을 수 없습니다.")
	}
	metadata, err := gameUIImageMetadata(p.UI)
	if err != nil {
		return empty, err
	}
	job := enginewire.GameUIProjectionJob{
		Kind: "gameUIProjection", ScreenID: screenID, Width: width, Height: height,
		Variables: map[string]json.RawMessage{}, ImageSizes: map[string]enginewire.GameUIImageSize{},
	}
	job.UI, err = json.Marshal(p.UI)
	if err != nil {
		return empty, err
	}
	for key, value := range variables {
		job.Variables[key] = append(json.RawMessage(nil), value...)
	}
	for id, size := range metadata {
		job.ImageSizes[id] = enginewire.GameUIImageSize{Width: size.Width, Height: size.Height, FileBytes: size.FileBytes, RGBABytes: size.RGBABytes}
	}
	encoded, err := enginewire.PayloadJSON(job)
	if err != nil {
		return empty, err
	}
	job, err = enginewire.ParseGameUIProjectionJob(encoded)
	if err != nil {
		return empty, err
	}
	var raw json.RawMessage
	if err = a.jobWithPriority(ctx, job, &raw, engineJobPriorityUrgent); err != nil {
		return empty, err
	}
	projection, err := enginewire.ParseGameUIProjection(raw, job)
	if err != nil {
		return empty, err
	}
	return projection, nil
}
