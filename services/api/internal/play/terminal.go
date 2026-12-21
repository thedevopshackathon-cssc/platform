package play

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/sim"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

// liveTerminal ties a stored terminal session to its running machine.
type liveTerminal struct {
	dbID        string
	simID       string
	teamID      string
	challengeID string
	sequence    atomic.Int64
}

// Attachment is what a WebSocket handler needs to talk to a team's machine.
type Attachment struct {
	Line   *sim.Terminal
	live   *liveTerminal
	player *Service
	// holder is the login session on the other end; only the question's driver may type.
	holder string
}

// ensureLive returns the team's running machine for a challenge, creating or rebuilding it when needed. After a restart the
// machine is rebuilt from its seed and the stored command log.
func (service *Service) ensureLive(ctx context.Context, teamID string, challengeID string) (*liveTerminal, terminal.Session, error) {
	key := teamID + "/" + challengeID
	lock := service.keyLock(key)
	lock.Lock()
	defer lock.Unlock()

	service.mu.Lock()
	existing := service.live[key]
	service.mu.Unlock()
	if existing != nil {
		session, err := service.Sim.Start(ctx, terminal.StartRequest{TeamID: teamID, ChallengeID: challengeID, Seed: service.Sessions.Seed(teamID, challengeID), PackVersion: 1})
		return existing, session, err
	}

	request := terminal.StartRequest{TeamID: teamID, ChallengeID: challengeID, Seed: service.Sessions.Seed(teamID, challengeID), PackVersion: 1}
	entry := &liveTerminal{teamID: teamID, challengeID: challengeID}
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text FROM terminal_sessions WHERE team_id = $1 AND challenge_id = $2 AND state = 'live'`, teamID, challengeID).Scan(&entry.dbID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = service.Store.Pool.QueryRow(ctx, `INSERT INTO terminal_sessions (team_id, challenge_id, pack_version, backend, seed) VALUES ($1, $2, 1, 'simulator', $3) RETURNING id::text`, teamID, challengeID, request.Seed).Scan(&entry.dbID)
	}
	if err != nil {
		return nil, terminal.Session{}, err
	}

	// Rebuild from the log: empty for a new session.
	rows, err := service.Store.Pool.Query(ctx, `SELECT sequence, input, at FROM command_log WHERE session_id = $1 ORDER BY sequence`, entry.dbID)
	if err != nil {
		return nil, terminal.Session{}, err
	}
	var log []terminal.LoggedInput
	for rows.Next() {
		var item terminal.LoggedInput
		if err := rows.Scan(&item.Sequence, &item.Data, &item.At); err != nil {
			rows.Close()
			return nil, terminal.Session{}, err
		}
		log = append(log, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, terminal.Session{}, err
	}
	session, err := service.Sim.Replay(ctx, request, log)
	if err != nil {
		return nil, terminal.Session{}, err
	}
	entry.simID = session.ID
	entry.sequence.Store(int64(len(log)))

	service.mu.Lock()
	service.live[key] = entry
	service.mu.Unlock()

	return entry, session, nil
}

// logInput stores one input before the machine sees it, so a restart can replay it.
func (service *Service) logInput(ctx context.Context, entry *liveTerminal, data []byte) error {
	sequence := entry.sequence.Add(1)
	_, err := service.Store.Pool.Exec(ctx, `INSERT INTO command_log (session_id, sequence, input, at) VALUES ($1, $2, $3, $4)`, entry.dbID, sequence, data, time.Now())

	return err
}

// Attach connects a WebSocket to a team's machine. The session must belong to the team.
func (service *Service) Attach(ctx context.Context, teamID string, sessionID string) (*Attachment, error) {
	var challengeID string
	err := service.Store.Pool.QueryRow(ctx, `SELECT challenge_id FROM terminal_sessions WHERE id = $1 AND team_id = $2 AND state = 'live'`, sessionID, teamID).Scan(&challengeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := service.requireRunning(ctx, challengeID, teamID); err != nil {
		return nil, err
	}
	entry, _, err := service.ensureLive(ctx, teamID, challengeID)
	if err != nil {
		return nil, err
	}

	return &Attachment{Line: service.Sim.NewTerminal(entry.simID), live: entry, player: service, holder: holderFrom(ctx)}, nil
}

// Handle passes keystrokes to the machine and returns what to draw. Each delivered input is logged first.
func (attachment *Attachment) Handle(ctx context.Context, keys []byte) ([]byte, error) {
	// Typing stops the moment the round is paused or ended, and nothing typed then is logged or run.
	if !attachment.player.roundIsRunning(ctx) {
		return nil, ErrRoundNotRunning
	}
	// Only the driver of the question types. A teammate who connected anyway is told so and nothing runs.
	if attachment.holder != "" && !attachment.player.ClaimDriver(attachment.live.teamID, attachment.live.challengeID, attachment.holder, false, true).Driver {
		return nil, ErrNotDriver
	}
	var logErr error
	out, err := attachment.Line.Handle(ctx, keys, func(data []byte) {
		if logErr == nil {
			logErr = attachment.player.logInput(ctx, attachment.live, data)
		}
	})
	if err == nil {
		err = logErr
	}

	return out, err
}

// ResetMachine throws a team's machine away and marks its session ended, so the next Open builds a fresh one from the seed.
func (service *Service) ResetMachine(ctx context.Context, teamID string, challengeID string) error {
	if err := service.requireRunning(ctx, challengeID, teamID); err != nil {
		return err
	}
	if err := service.requireDriver(ctx, teamID, challengeID); err != nil {
		return err
	}
	key := teamID + "/" + challengeID
	lock := service.keyLock(key)
	lock.Lock()
	defer lock.Unlock()

	service.mu.Lock()
	entry := service.live[key]
	delete(service.live, key)
	service.mu.Unlock()
	if entry != nil {
		if err := service.Sim.Destroy(ctx, entry.simID); err != nil {
			return err
		}
	}
	_, err := service.Store.Pool.Exec(ctx, `UPDATE terminal_sessions SET state = 'destroyed' WHERE team_id = $1 AND challenge_id = $2 AND state = 'live'`, teamID, challengeID)

	return err
}

// roundIsRunning reports whether round 1 is running, from a one second cache.
func (service *Service) roundIsRunning(ctx context.Context) bool {
	service.roundMu.Lock()
	defer service.roundMu.Unlock()

	if time.Since(service.roundCheckAt) < time.Second {
		return service.roundRunning
	}
	var status string
	var preparing bool
	if err := service.Store.Pool.QueryRow(ctx, `SELECT status, preparing FROM round_state WHERE round = 1`).Scan(&status, &preparing); err != nil {
		// If the status cannot be read, do not lock everyone out of their machines.
		return true
	}
	service.roundRunning = status == "running" && !preparing
	service.roundCheckAt = time.Now()

	return service.roundRunning
}

// forgetRoundStatus drops the cached round status after an organiser changes it.
func (service *Service) forgetRoundStatus() {
	service.roundMu.Lock()
	service.roundCheckAt = time.Time{}
	service.roundMu.Unlock()
}
