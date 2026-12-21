package play

import (
	"context"
	"errors"
	"sync"
	"time"
)

// One person at a time works on a question. A team shares one login and one server per question, so two teammates typing
// into the same server would undo each other's work, and one pressing Reset or Skip would wipe the other's. The first person
// to act on a question becomes its driver; teammates who open it wait, and the lock frees itself when the driver goes quiet.

// How long a driver keeps a question.
const (
	// While their page is open the lock holds for ten minutes of no typing or Check, enough to read a long story.
	driverThinkingLease = 10 * time.Minute
	// Once their page is gone (closed tab, lost connection) it holds three minutes from the last sign of life.
	driverAwayLease = 3 * time.Minute
	// A page counts as open while it has been heard from within this time (it reports every 20 seconds).
	driverSeenWindow = 45 * time.Second
	// A teammate may take the question over once its driver has not been heard from for this long.
	driverTakeoverAfter = 60 * time.Second
)

// ErrNotDriver means another person on the team is working on the question.
var ErrNotDriver = errors.New("play: a teammate is working on this question")

type driverEntry struct {
	holder     string
	lastActive time.Time // the driver typed, pressed Check, opened the question
	lastSeen   time.Time // the driver's page reported in
}

// DriverState is what a person learns when they ask for a question.
type DriverState struct {
	// Driver is true when the caller holds the question and may type, check, skip and reset.
	Driver bool
	// CanTakeOver is true when the driver's page has gone quiet long enough for a teammate to take the question over.
	CanTakeOver bool
	// SecondsLeft is roughly how long until the lock frees itself, when someone else holds it.
	SecondsLeft int
}

type holderKey struct{}

// WithHolder marks a context as belonging to one login session, so actions on a question know who is acting. Without a holder
// (the organisers' tools, tests of the simulator) the lock is not checked.
func WithHolder(ctx context.Context, holder string) context.Context {
	return context.WithValue(ctx, holderKey{}, holder)
}

func holderFrom(ctx context.Context) string {
	holder, _ := ctx.Value(holderKey{}).(string)

	return holder
}

// driverLocks holds who is driving which question. It lives in memory: after an api restart nobody holds anything and the next
// person to act becomes the driver, which is the right answer, because everyone's pages reconnect anyway.
type driverLocks struct {
	mu      sync.Mutex
	entries map[string]*driverEntry
}

// remaining is how long the entry still holds, zero or less when it has expired.
func (entry *driverEntry) remaining(now time.Time) time.Duration {
	if now.Sub(entry.lastSeen) < driverSeenWindow {
		return entry.lastActive.Add(driverThinkingLease).Sub(now)
	}
	latest := entry.lastActive
	if entry.lastSeen.After(latest) {
		latest = entry.lastSeen
	}

	return latest.Add(driverAwayLease).Sub(now)
}

// ClaimDriver asks for a question on behalf of one login session. A free question (or one whose driver has gone) becomes the
// caller's. A caller who already holds it keeps it; active says whether this was real activity (typing, Check, opening) or only
// the page reporting in. takeOver claims a held question whose driver has been silent for a minute.
func (service *Service) ClaimDriver(teamID string, challengeID string, holder string, takeOver bool, active bool) DriverState {
	locks := &service.drivers
	locks.mu.Lock()
	defer locks.mu.Unlock()
	if locks.entries == nil {
		locks.entries = map[string]*driverEntry{}
	}
	key := teamID + "/" + challengeID
	now := time.Now()
	entry := locks.entries[key]

	mine := entry != nil && entry.holder == holder
	free := entry == nil || entry.remaining(now) <= 0
	silent := entry != nil && now.Sub(entry.lastSeen) >= driverTakeoverAfter
	switch {
	case mine:
		entry.lastSeen = now
		if active {
			entry.lastActive = now
		}

		return DriverState{Driver: true}
	case free, takeOver && silent:
		locks.entries[key] = &driverEntry{holder: holder, lastActive: now, lastSeen: now}

		return DriverState{Driver: true}
	}

	return DriverState{CanTakeOver: silent, SecondsLeft: max(int(entry.remaining(now).Seconds()), 0)}
}

// DriverBusy reports whether someone other than the caller holds a question, for the list of challenges. It claims nothing.
func (service *Service) DriverBusy(teamID string, challengeID string, holder string) bool {
	locks := &service.drivers
	locks.mu.Lock()
	defer locks.mu.Unlock()
	entry := locks.entries[teamID+"/"+challengeID]

	return entry != nil && entry.holder != holder && entry.remaining(time.Now()) > 0
}

// ReleaseDriver gives a question up, when the caller holds it (leaving the page on purpose).
func (service *Service) ReleaseDriver(teamID string, challengeID string, holder string) {
	locks := &service.drivers
	locks.mu.Lock()
	defer locks.mu.Unlock()
	key := teamID + "/" + challengeID
	if entry := locks.entries[key]; entry != nil && entry.holder == holder {
		delete(locks.entries, key)
	}
}

// requireDriver lets an action through only for the question's driver. It counts as activity, and a free question becomes the
// caller's, so the first person to act is the driver. Without a holder on the context nothing is checked.
func (service *Service) requireDriver(ctx context.Context, teamID string, challengeID string) error {
	holder := holderFrom(ctx)
	if holder == "" {
		return nil
	}
	if !service.ClaimDriver(teamID, challengeID, holder, false, true).Driver {
		return ErrNotDriver
	}

	return nil
}

// LockStatus is the page asking about a question: the driver's page reports in (active false), and a teammate's page asks again
// and again until the question is free, or takes it over (takeOver).
func (service *Service) LockStatus(ctx context.Context, teamID string, challengeID string, holder string, takeOver bool) (DriverState, error) {
	released, err := service.isReleased(ctx, challengeID)
	if err != nil {
		return DriverState{}, err
	}
	if !released {
		return DriverState{}, ErrNotFound
	}

	return service.ClaimDriver(teamID, challengeID, holder, takeOver, false), nil
}
