package play

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------- passwords and machines

// temporaryPasswordAlphabet has no look-alike characters (no 0 and O, no 1 and l), so it can be read out loud.
const temporaryPasswordAlphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func randomPassword(length int) (string, error) {
	raw := make([]byte, length)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	out := make([]byte, length)
	for index, value := range raw {
		out[index] = temporaryPasswordAlphabet[int(value)%len(temporaryPasswordAlphabet)]
	}

	return string(out), nil
}

// ResetTeamPassword sets a one-time password for a team that is locked out. The team must choose its own at the next login.
func (service *Service) ResetTeamPassword(ctx context.Context, adminID string, teamID string) (*Team, string, error) {
	temporary, err := randomPassword(14)
	if err != nil {
		return nil, "", err
	}
	hash, err := service.Hasher.Hash(temporary)
	if err != nil {
		return nil, "", err
	}
	team := &Team{}
	err = service.Store.Pool.QueryRow(ctx, `UPDATE teams SET password_hash = $2, must_change_password = true WHERE id = $1 RETURNING id::text, name, leader_email, status`, teamID, hash).Scan(&team.ID, &team.Name, &team.Email, &team.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	// Everyone signed in as this team is signed out, so only the new password works.
	_ = service.Sessions.DeleteForTeam(ctx, teamID)
	service.Audit(ctx, adminID, "team.reset-password", teamID, nil)

	return team, temporary, nil
}

// ResetTeamMachines gives a team fresh machines for every challenge. Points and finished questions stay.
func (service *Service) ResetTeamMachines(ctx context.Context, adminID string, teamID string) (*Team, error) {
	team := &Team{}
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, name, leader_email, status FROM teams WHERE id = $1`, teamID).Scan(&team.ID, &team.Name, &team.Email, &team.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	service.mu.Lock()
	gone := []*liveTerminal{}
	for key, entry := range service.live {
		if strings.HasPrefix(key, teamID+"/") {
			gone = append(gone, entry)
			delete(service.live, key)
		}
	}
	service.mu.Unlock()
	for _, entry := range gone {
		_ = service.Sim.Destroy(ctx, entry.simID)
	}
	if _, err := service.Store.Pool.Exec(ctx, `UPDATE terminal_sessions SET state = 'destroyed' WHERE team_id = $1 AND state = 'live'`, teamID); err != nil {
		return nil, err
	}
	service.Audit(ctx, adminID, "team.reset-machines", teamID, map[string]any{"machines": len(gone)})

	return team, nil
}

// ---------------------------------------------------------------- announcements

// Announcement is a message from the organisers to every team.
type Announcement struct {
	ID        string
	Body      string
	CreatedAt time.Time
}

// CreateAnnouncement saves a message and pushes it to every team at once.
func (service *Service) CreateAnnouncement(ctx context.Context, adminID string, body string) (*Announcement, error) {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 1000 {
		return nil, FieldErrors{"body": "Write between 1 and 1000 characters."}
	}
	item := &Announcement{}
	err := service.Store.Pool.QueryRow(ctx, `INSERT INTO announcements (body, created_by) VALUES ($1, $2) RETURNING id::text, body, created_at`, body, adminID).Scan(&item.ID, &item.Body, &item.CreatedAt)
	if err != nil {
		return nil, err
	}
	service.Audit(ctx, adminID, "announcement.create", item.ID, nil)
	service.Hub.Publish(eventFor("all", "announcement", map[string]any{"id": item.ID, "body": item.Body, "createdAt": item.CreatedAt}))

	return item, nil
}

// ListAnnouncements returns the newest messages first.
func (service *Service) ListAnnouncements(ctx context.Context) ([]Announcement, error) {
	rows, err := service.Store.Pool.Query(ctx, `SELECT id::text, body, created_at FROM announcements ORDER BY created_at DESC, id DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Announcement{}
	for rows.Next() {
		var item Announcement
		if err := rows.Scan(&item.ID, &item.Body, &item.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

// ---------------------------------------------------------------- audit log and corrections

// AuditEntry is one organiser action.
type AuditEntry struct {
	ID         int64
	AdminEmail *string
	Action     string
	Target     *string
	Detail     json.RawMessage
	CreatedAt  time.Time
}

// AuditLog returns the newest actions first. before is the id to continue from.
func (service *Service) AuditLog(ctx context.Context, limit int, before int64) ([]AuditEntry, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	if before <= 0 {
		before = math.MaxInt64
	}
	rows, err := service.Store.Pool.Query(ctx, `
		SELECT a.id, u.email, a.action, a.target, a.detail, a.created_at
		FROM audit_log a LEFT JOIN admin_users u ON u.id = a.admin_id
		WHERE a.id < $1 ORDER BY a.id DESC LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AuditEntry{}
	for rows.Next() {
		var entry AuditEntry
		if err := rows.Scan(&entry.ID, &entry.AdminEmail, &entry.Action, &entry.Target, &entry.Detail, &entry.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, entry)
	}

	return list, rows.Err()
}

// ScoreCorrection is a ledger row an organiser added by hand.
type ScoreCorrection struct {
	ID        int64
	TeamID    string
	Points    int
	Reason    string
	CreatedAt time.Time
}

// AddCorrection appends a correction to the ledger. History is never edited.
func (service *Service) AddCorrection(ctx context.Context, adminID string, teamID string, points int, reason string) (*ScoreCorrection, error) {
	reason = strings.TrimSpace(reason)
	fields := FieldErrors{}
	if points == 0 || points < -1000 || points > 1000 {
		fields["points"] = "Use a number between -1000 and 1000, not zero."
	}
	if len(reason) < 5 || len(reason) > 500 {
		fields["reason"] = "Give a reason of at least 5 characters."
	}
	if len(fields) > 0 {
		return nil, fields
	}
	correction := &ScoreCorrection{TeamID: teamID, Points: points, Reason: reason}
	err := service.Store.Pool.QueryRow(ctx, `INSERT INTO score_entries (team_id, kind, points, reason, created_by) VALUES ($1, 'correction', $2, $3, $4) RETURNING id, created_at`, teamID, points, reason, adminID).Scan(&correction.ID, &correction.CreatedAt)
	if err != nil {
		// A team id that does not exist breaks the foreign key.
		return nil, ErrNotFound
	}
	service.Audit(ctx, adminID, "score.correction", teamID, map[string]any{"points": points, "reason": reason})
	service.publishScore(teamID)

	return correction, nil
}

// ---------------------------------------------------------------- first-solver bonus

// firstSolverBonus is the points the first team to finish a challenge gets: a share of the challenge's points that fades
// to nothing over the decay time, counted from the moment the challenge was released.
func (service *Service) firstSolverBonus(points int, sinceRelease time.Duration) int {
	percent := service.Config.Event.Scoring.FirstSolverBonusPercent
	decay := time.Duration(service.Config.Event.Scoring.BonusDecayMinutes) * time.Minute
	if percent <= 0 || decay <= 0 || sinceRelease >= decay {
		return 0
	}
	if sinceRelease < 0 {
		sinceRelease = 0
	}
	remaining := 1 - float64(sinceRelease)/float64(decay)

	return int(math.Round(float64(points) * float64(percent) / 100 * remaining))
}

// awardFirstSolverBonus runs inside the scoring transaction. The unique index allows one bonus per challenge, so when two teams
// finish together only the one the database sees first gets it.
func (service *Service) awardFirstSolverBonus(ctx context.Context, tx pgx.Tx, teamID string, challengeID string) error {
	var points int
	var sinceRelease float64
	err := tx.QueryRow(ctx, `
		SELECT c.points, extract(epoch FROM now() - r.released_at)::float8
		FROM challenges c
		JOIN release_items i ON i.challenge_id = c.id AND i.round = c.round
		JOIN releases r ON r.id = i.release_id
		WHERE c.id = $1 AND c.pack_version = 1`, challengeID).Scan(&points, &sinceRelease)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	bonus := service.firstSolverBonus(points, time.Duration(sinceRelease*float64(time.Second)))
	if bonus <= 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO score_entries (team_id, challenge_id, kind, points, reason) VALUES ($1, $2, 'first_solver_bonus', $3, 'first team to finish') ON CONFLICT DO NOTHING`, teamID, challengeID, bonus)

	return err
}

// ---------------------------------------------------------------- leaderboard freeze

const snapshotKey = "leaderboard_snapshot"

// storeSnapshot keeps the standings as they are now. While the board is frozen everyone sees this copy.
func (service *Service) storeSnapshot(ctx context.Context) error {
	rows, err := service.liveLeaderboard(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	_, err = service.Store.Pool.Exec(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET value = $2, updated_at = now()`, snapshotKey, body)

	return err
}

func (service *Service) clearSnapshot(ctx context.Context) error {
	_, err := service.Store.Pool.Exec(ctx, `DELETE FROM app_settings WHERE key = $1`, snapshotKey)

	return err
}

// frozenSnapshot returns the standings saved at freeze time, or false when the board is not frozen.
func (service *Service) frozenSnapshot(ctx context.Context) ([]LeaderboardRow, bool, error) {
	var frozen bool
	if err := service.Store.Pool.QueryRow(ctx, `SELECT frozen FROM round_state WHERE round = 1`).Scan(&frozen); err != nil || !frozen {
		return nil, false, err
	}
	var body []byte
	err := service.Store.Pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = $1`, snapshotKey).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var rows []LeaderboardRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, false, err
	}

	return rows, true, nil
}
