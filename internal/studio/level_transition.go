package studioapp

import (
	"errors"
	"math"
	"time"
)

// These budgets belong to the whole play session, not an engine child. Starting
// a new child must not reset protection against start -> portal cycles. Keep
// the same limits in web/runtime/levels.js for exported HTML games.
type levelTransitionBudget struct {
	rapid int
	times []time.Time
}

func (b *levelTransitionBudget) allow(now time.Time, playTime float64) error {
	if math.IsNaN(playTime) || math.IsInf(playTime, 0) || playTime < 0 {
		return errors.New("레벨의 플레이 시간 정보를 확인할 수 없습니다.")
	}
	if playTime < 0.25 {
		b.rapid++
	} else {
		b.rapid = 0
	}
	if b.rapid > 16 {
		return errors.New("0.25초 미만 레벨 전환이 16회 연속 발생했습니다. 시작·포탈 행동의 반복을 수정한 뒤 다시 플레이하세요.")
	}
	first := 0
	for first < len(b.times) && now.Sub(b.times[first]) >= 10*time.Second {
		first++
	}
	copy(b.times, b.times[first:])
	b.times = b.times[:len(b.times)-first]
	if len(b.times) >= 32 {
		return errors.New("10초 동안 레벨 전환 32회 한도를 넘었습니다. 이동 규칙을 수정한 뒤 다시 플레이하세요.")
	}
	b.times = append(b.times, now)
	return nil
}
