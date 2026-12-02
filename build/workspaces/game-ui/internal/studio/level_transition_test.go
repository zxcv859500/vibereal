package studioapp

import (
	"math"
	"testing"
	"time"
)

func TestLevelTransitionBudgets(t *testing.T) {
	start := time.Unix(100, 0)
	var budget levelTransitionBudget
	// Slow loading must not hide an immediate start/portal cycle.
	for i := 0; i < 16; i++ {
		if err := budget.allow(start.Add(time.Duration(i)*time.Minute), 0.03); err != nil {
			t.Fatal(err)
		}
	}
	if budget.allow(start.Add(16*time.Minute), 0.03) == nil {
		t.Fatal("start/portal cycle across slow level loads was allowed")
	}
	// Meaningful play resets the consecutive fast-transition budget.
	if err := budget.allow(start.Add(17*time.Minute), 0.25); err != nil {
		t.Fatal(err)
	}
	if err := budget.allow(start.Add(18*time.Minute), 0); err != nil {
		t.Fatal(err)
	}
	budget = levelTransitionBudget{}
	for i := 0; i < 32; i++ {
		if err := budget.allow(start.Add(time.Duration(i)*250*time.Millisecond), 0.25); err != nil {
			t.Fatal(err)
		}
	}
	if budget.allow(start.Add(8*time.Second), 0.25) == nil {
		t.Fatal("fast timer/portal cycle bypassed session rate limit")
	}
	if err := budget.allow(start.Add(10*time.Second), 0.25); err != nil {
		t.Fatalf("expired transition must leave rolling window: %v", err)
	}
	for _, invalid := range []float64{-1, math.NaN(), math.Inf(1)} {
		if budget.allow(start, invalid) == nil {
			t.Fatal("invalid play time bypassed transition guard")
		}
	}
}

func TestStopResetsLevelTransitionBudget(t *testing.T) {
	d := &desktop{transitions: levelTransitionBudget{rapid: 16, times: []time.Time{time.Now()}}}
	d.stop()
	if d.transitions.rapid != 0 || len(d.transitions.times) != 0 {
		t.Fatal("new play inherited the previous session budget")
	}
}
