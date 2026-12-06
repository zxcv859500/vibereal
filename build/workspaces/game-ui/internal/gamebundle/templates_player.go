//go:build gameplayer

package gamebundle

import (
	"errors"
	"io"
)

// The standalone player contains no editor export templates.
func OpenTemplate(string) (io.ReadCloser, error) {
	return nil, errors.New("게임 플레이어에서는 내보내기를 사용할 수 없습니다.")
}

func SupportsSavegameRuntime() bool { return false }
