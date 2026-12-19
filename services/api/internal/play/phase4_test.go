package play

import (
	"testing"
	"time"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/config"
)

func TestFirstSolverBonusFadesToNothing(t *testing.T) {
	service := &Service{Config: &config.Config{Event: config.Event{Scoring: config.Scoring{FirstSolverBonusPercent: 20, BonusDecayMinutes: 30}}}}
	cases := []struct {
		points int
		after  time.Duration
		want   int
	}{
		{25, 0, 5},
		{25, 15 * time.Minute, 3},
		{25, 29 * time.Minute, 0},
		{25, 30 * time.Minute, 0},
		{25, 2 * time.Hour, 0},
		{100, 0, 20},
		{100, 15 * time.Minute, 10},
		{25, -time.Minute, 5},
	}
	for _, item := range cases {
		if got := service.firstSolverBonus(item.points, item.after); got != item.want {
			t.Errorf("%d points after %v: want %d, got %d", item.points, item.after, item.want, got)
		}
	}

	off := &Service{Config: &config.Config{Event: config.Event{Scoring: config.Scoring{FirstSolverBonusPercent: 0, BonusDecayMinutes: 30}}}}
	if got := off.firstSolverBonus(25, 0); got != 0 {
		t.Errorf("a zero percent bonus must give nothing, got %d", got)
	}
}
