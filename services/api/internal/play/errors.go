// Package play is the application layer: teams, challenges, terminal sessions, verify and scoring.
package play

import "errors"

// Errors the HTTP layer turns into problem responses.
var (
	ErrNotFound        = errors.New("play: not found")
	ErrRoundNotRunning = errors.New("play: the round is not running")
	ErrConflict        = errors.New("play: conflict")
	ErrRateLimited     = errors.New("play: rate limited")
	ErrInvalid         = errors.New("play: invalid input")
	ErrForbidden       = errors.New("play: not allowed")
	ErrStepSkipped     = errors.New("play: the question was skipped")
)
