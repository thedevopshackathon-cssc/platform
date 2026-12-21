package play

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// roundTimers makes a round freeze and end by itself. Organisers can still do both by hand (and a round they ended early stays
// ended); these timers are the safety net for a forgotten button or a laptop that died.
type roundTimers struct {
	mu     sync.Mutex
	frozen map[int]bool // rounds this process has already frozen, so an organiser's "unfreeze" is not undone every tick
}

// TickRounds looks at every running round once: it freezes the board when only the freeze window is left and ends the round when
// its time is up. A paused round counts its pauses, as the countdown does.
func (service *Service) TickRounds(ctx context.Context) error {
	states, err := service.RoundStates(ctx)
	if err != nil {
		return err
	}
	if service.timers.frozen == nil {
		service.timers.mu.Lock()
		service.timers.frozen = map[int]bool{}
		service.timers.mu.Unlock()
	}
	freezeBefore := time.Duration(service.Config.Event.Scoring.LeaderboardFreezeMinutes) * time.Minute
	for _, state := range states {
		if state.Status != "running" || state.EndsAt == nil {
			continue
		}
		left := time.Until(*state.EndsAt)
		switch {
		case left <= 0:
			slog.Info("round time is up, ending it", "round", state.Round)
			if _, err := service.RoundAction(ctx, "", state.Round, "end"); err != nil {
				return err
			}
		case freezeBefore > 0 && left <= freezeBefore && !state.Frozen:
			service.timers.mu.Lock()
			already := service.timers.frozen[state.Round]
			service.timers.frozen[state.Round] = true
			service.timers.mu.Unlock()
			if already {
				continue
			}
			slog.Info("freezing the leaderboard", "round", state.Round)
			if _, err := service.RoundAction(ctx, "", state.Round, "freeze"); err != nil {
				return err
			}
		}
	}

	return nil
}

// RunRoundTimers calls TickRounds every 15 seconds until the context ends.
func (service *Service) RunRoundTimers(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := service.TickRounds(ctx); err != nil {
				slog.Error("round timer failed", "error", err)
			}
		}
	}
}
