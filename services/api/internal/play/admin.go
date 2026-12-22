package play

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/events"
)

func eventFor(topic string, name string, data any) events.Event {
	return events.Event{Topic: topic, Name: name, Data: data}
}

// Admin is an organiser account.
type Admin struct {
	ID    string
	Email string
	Role  string
}

// AdminLogin checks an organiser's email and password.
func (service *Service) AdminLogin(ctx context.Context, email string, password string) (*Admin, error) {
	admin := &Admin{}
	var hash string
	var disabled bool
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, email, role, password_hash, disabled FROM admin_users WHERE lower(email) = lower($1)`, strings.TrimSpace(email)).Scan(&admin.ID, &admin.Email, &admin.Role, &hash, &disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		service.Hasher.DummyCheck(password)
		return nil, ErrBadLogin
	}
	if err != nil {
		return nil, err
	}
	if ok, _ := service.Hasher.Check(password, hash); !ok || disabled {
		return nil, ErrBadLogin
	}

	return admin, nil
}

// AdminByID loads an organiser for a session.
func (service *Service) AdminByID(ctx context.Context, id string) (*Admin, error) {
	admin := &Admin{}
	var disabled bool
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, email, role, disabled FROM admin_users WHERE id = $1`, id).Scan(&admin.ID, &admin.Email, &admin.Role, &disabled)
	if errors.Is(err, pgx.ErrNoRows) || disabled {
		return nil, ErrNotFound
	}

	return admin, err
}

// Audit records an admin action in the append-only log.
func (service *Service) Audit(ctx context.Context, adminID string, action string, target string, detail map[string]any) {
	body, _ := json.Marshal(detail)
	_, _ = service.Store.Pool.Exec(ctx, `INSERT INTO audit_log (admin_id, action, target, detail) VALUES (nullif($1, '')::uuid, $2, $3, $4)`, adminID, action, target, body)
}

// AdminTeam is a team as an organiser sees it.
type AdminTeam struct {
	Team
	Members   []Member
	Points    int
	CreatedAt time.Time
}

// ListTeams returns teams, optionally only one status.
func (service *Service) ListTeams(ctx context.Context, status string) ([]AdminTeam, error) {
	rows, err := service.Store.Pool.Query(ctx, `
		SELECT t.id::text, t.name, t.leader_email, t.status, t.created_at, coalesce((SELECT sum(points) FROM score_entries WHERE team_id = t.id), 0)::int
		FROM teams t WHERE $1 = '' OR t.status = $1 ORDER BY t.created_at`, status)
	if err != nil {
		return nil, err
	}
	teams := []AdminTeam{}
	for rows.Next() {
		var team AdminTeam
		if err := rows.Scan(&team.ID, &team.Name, &team.Email, &team.Status, &team.CreatedAt, &team.Points); err != nil {
			rows.Close()
			return nil, err
		}
		teams = append(teams, team)
	}
	rows.Close()
	for index := range teams {
		if teams[index].Members, err = service.Members(ctx, teams[index].ID); err != nil {
			return nil, err
		}
	}

	return teams, nil
}

// TeamAction changes a team's status: approve, reject, disqualify or reinstate.
func (service *Service) TeamAction(ctx context.Context, adminID string, teamID string, action string, reason string) (*Team, error) {
	next := map[string]string{"approve": "approved", "reject": "rejected", "disqualify": "disqualified", "reinstate": "approved"}[action]
	if next == "" {
		return nil, ErrInvalid
	}
	team := &Team{}
	err := service.Store.Pool.QueryRow(ctx, `UPDATE teams SET status = $2 WHERE id = $1 RETURNING id::text, name, leader_email, status`, teamID, next).Scan(&team.ID, &team.Name, &team.Email, &team.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if next == "disqualified" || next == "rejected" {
		_ = service.Sessions.DeleteForTeam(ctx, teamID)
	}
	service.Audit(ctx, adminID, "team."+action, teamID, map[string]any{"reason": reason})
	service.Hub.Publish(eventFor("leaderboard", "changed", nil))

	return team, nil
}

// Release is one release action.
type Release struct {
	ID           string
	Round        int
	Label        string
	ChallengeIDs []string
	ReleasedAt   time.Time
	ReleasedBy   string
}

// CreateRelease opens challenges to every team at once. It is one way and idempotent: the same key returns the first release,
// and a challenge that is already open cannot be released again.
func (service *Service) CreateRelease(ctx context.Context, adminID string, key string, round int, ids []string, label string) (*Release, bool, error) {
	if round != 1 && round != 2 || len(ids) == 0 || len(key) < 8 {
		return nil, false, ErrInvalid
	}
	existing, err := service.releaseByKey(ctx, key)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}

	release := &Release{Round: round, Label: label, ChallengeIDs: ids}
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		var labelValue *string
		if label != "" {
			labelValue = &label
		}
		if err := tx.QueryRow(ctx, `INSERT INTO releases (round, idempotency_key, released_by, label) VALUES ($1, $2, $3, $4) RETURNING id::text, released_at`, round, key, adminID, labelValue).Scan(&release.ID, &release.ReleasedAt); err != nil {
			return err
		}
		for _, id := range ids {
			var known bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM challenges WHERE id = $1)`, id).Scan(&known); err != nil {
				return err
			}
			if !known {
				return ErrNotFound
			}
			if _, err := tx.Exec(ctx, `INSERT INTO release_items (release_id, round, challenge_id) VALUES ($1, $2, $3)`, release.ID, round, id); err != nil {
				return err
			}
		}

		return nil
	})
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		if again, lookup := service.releaseByKey(ctx, key); lookup == nil && again != nil {
			return again, false, nil
		}

		return nil, false, ErrConflict
	}
	if err != nil {
		return nil, false, err
	}
	_ = service.Store.Pool.QueryRow(ctx, `SELECT email FROM admin_users WHERE id = $1`, adminID).Scan(&release.ReleasedBy)
	service.Audit(ctx, adminID, "release.create", release.ID, map[string]any{"round": round, "challenges": ids, "label": label})
	service.Hub.Publish(eventFor("all", "release", map[string]any{"challengeIds": ids, "releasedAt": release.ReleasedAt}))

	return release, true, nil
}

func (service *Service) releaseByKey(ctx context.Context, key string) (*Release, error) {
	release := &Release{}
	var label *string
	err := service.Store.Pool.QueryRow(ctx, `SELECT r.id::text, r.round, r.label, r.released_at, a.email FROM releases r JOIN admin_users a ON a.id = r.released_by WHERE r.idempotency_key = $1`, key).Scan(&release.ID, &release.Round, &label, &release.ReleasedAt, &release.ReleasedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if label != nil {
		release.Label = *label
	}
	release.ChallengeIDs, err = service.releaseItems(ctx, release.ID)

	return release, err
}

func (service *Service) releaseItems(ctx context.Context, releaseID string) ([]string, error) {
	rows, err := service.Store.Pool.Query(ctx, `SELECT challenge_id FROM release_items WHERE release_id = $1 ORDER BY challenge_id`, releaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	return ids, rows.Err()
}

// ListReleases returns the release actions, newest first.
// TakeBack closes released challenges again. Teams stop seeing them at once and cannot open them. Points, progress and the
// machines stay as they were, and releasing a challenge again brings everything back. It is written to the audit log.
func (service *Service) TakeBack(ctx context.Context, adminID string, round int, ids []string) (int, error) {
	if round != 1 && round != 2 || len(ids) == 0 {
		return 0, ErrInvalid
	}
	tag, err := service.Store.Pool.Exec(ctx, `DELETE FROM release_items WHERE round = $1 AND challenge_id = ANY($2)`, round, ids)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrConflict
	}
	service.Audit(ctx, adminID, "release.take_back", itoa(round), map[string]any{"round": round, "challenges": ids})
	service.Hub.Publish(eventFor("all", "release", map[string]any{"challengeIds": ids, "takenBack": true}))

	return int(tag.RowsAffected()), nil
}

func (service *Service) ListReleases(ctx context.Context) ([]Release, error) {
	rows, err := service.Store.Pool.Query(ctx, `SELECT r.id::text, r.round, r.label, r.released_at, a.email FROM releases r JOIN admin_users a ON a.id = r.released_by ORDER BY r.released_at DESC`)
	if err != nil {
		return nil, err
	}
	list := []Release{}
	for rows.Next() {
		var release Release
		var label *string
		if err := rows.Scan(&release.ID, &release.Round, &label, &release.ReleasedAt, &release.ReleasedBy); err != nil {
			rows.Close()
			return nil, err
		}
		if label != nil {
			release.Label = *label
		}
		list = append(list, release)
	}
	rows.Close()
	for index := range list {
		if list[index].ChallengeIDs, err = service.releaseItems(ctx, list[index].ID); err != nil {
			return nil, err
		}
	}

	return list, nil
}

// AdminChallenge is a challenge with its release state, for the admin list.
type AdminChallenge struct {
	ID          string
	Title       string
	Track       string
	Difficulty  string
	Points      int
	StepCount   int
	Released    bool
	ReleasedAt  *time.Time
	TeamsOpened int
	TeamsSolved int
}

// AdminChallenges lists every challenge in the pack.
func (service *Service) AdminChallenges(ctx context.Context, round int) ([]AdminChallenge, error) {
	rows, err := service.Store.Pool.Query(ctx, `
		SELECT c.id, c.track, c.difficulty, c.points, c.step_count, r.released_at,
		       (SELECT count(*) FROM team_challenges tc WHERE tc.challenge_id = c.id)::int,
		       (SELECT count(*) FROM team_challenges tc WHERE tc.challenge_id = c.id AND tc.completed_at IS NOT NULL)::int
		FROM challenges c
		LEFT JOIN release_items ri ON ri.challenge_id = c.id AND ri.round = $1
		LEFT JOIN releases r ON r.id = ri.release_id
		WHERE c.pack_version = 1 ORDER BY c.track, c.points, c.id`, round)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AdminChallenge{}
	for rows.Next() {
		var item AdminChallenge
		if err := rows.Scan(&item.ID, &item.Track, &item.Difficulty, &item.Points, &item.StepCount, &item.ReleasedAt, &item.TeamsOpened, &item.TeamsSolved); err != nil {
			return nil, err
		}
		item.Released = item.ReleasedAt != nil
		if preview, err := service.Sim.Preview(item.ID, 0); err == nil {
			item.Title = preview.Title
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

// RoundState is the control state of one round.
type RoundState struct {
	Round     int
	Status    string
	StartedAt *time.Time
	EndedAt   *time.Time
	Frozen    bool
	NextNote  *string
	// PlannedStart is the date from config/event.yaml, for the countdown before the round starts.
	PlannedStart *time.Time
	// EndsAt is when the round ends if nothing else is paused: the start plus the round length plus every pause so far.
	// While the round is paused it moves later by the second, so the time left stays put.
	EndsAt *time.Time
	// ChallengeCount is how many challenges the round has in all, released or not, so the portal can show a locked tile for each
	// one that is not open yet.
	ChallengeCount int
	// Preparing is true while an organiser has switched the portal to the waiting scene: no challenges are shown at all.
	Preparing bool
}

// RoundStates returns both rounds.
func (service *Service) RoundStates(ctx context.Context) ([]RoundState, error) {
	rows, err := service.Store.Pool.Query(ctx, `SELECT round, status, started_at, ended_at, frozen, next_release_note, paused_at, paused_seconds, preparing FROM round_state ORDER BY round`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := []RoundState{}
	for rows.Next() {
		var state RoundState
		var pausedAt *time.Time
		var pausedSeconds int
		if err := rows.Scan(&state.Round, &state.Status, &state.StartedAt, &state.EndedAt, &state.Frozen, &state.NextNote, &pausedAt, &pausedSeconds, &state.Preparing); err != nil {
			return nil, err
		}
		state.PlannedStart, state.EndsAt = service.roundClock(state, pausedAt, pausedSeconds)
		if err := service.Store.Pool.QueryRow(ctx, `SELECT count(DISTINCT id) FROM challenges WHERE round = $1`, state.Round).Scan(&state.ChallengeCount); err != nil {
			return nil, err
		}
		states = append(states, state)
	}

	return states, rows.Err()
}

// roundClock works out the planned start and the end time of one round for the countdown screens.
func (service *Service) roundClock(state RoundState, pausedAt *time.Time, pausedSeconds int) (*time.Time, *time.Time) {
	settings := service.Config.Event.Round1
	if state.Round == 2 {
		settings = service.Config.Event.Round2
	}
	var planned *time.Time
	if !settings.PlannedStart.IsZero() {
		planned = &settings.PlannedStart
	}
	if state.StartedAt == nil || state.Status == "ended" || settings.DurationHours <= 0 {
		return planned, nil
	}
	ends := state.StartedAt.Add(time.Duration(settings.DurationHours*float64(time.Hour)) + time.Duration(pausedSeconds)*time.Second)
	if pausedAt != nil && state.Status == "paused" {
		ends = ends.Add(time.Since(*pausedAt))
	}

	return planned, &ends
}

// RoundAction starts, pauses, resumes or ends a round, or freezes the leaderboard.
func (service *Service) RoundAction(ctx context.Context, adminID string, round int, action string) (*RoundState, error) {
	transitions := map[string][2]string{
		"start":  {"not_started", "running"},
		"pause":  {"running", "paused"},
		"resume": {"paused", "running"},
		"end":    {"", "ended"},
	}
	switch action {
	case "reset":
		// Put the round back to "not started" so it can be rehearsed again: the clock, the freeze and the waiting scene are cleared.
		// Teams, scores and released challenges are left alone.
		if _, err := service.Store.Pool.Exec(ctx, `
			UPDATE round_state SET status = 'not_started', started_at = NULL, ended_at = NULL, frozen = false, preparing = false,
			    paused_at = NULL, paused_seconds = 0
			WHERE round = $1`, round); err != nil {
			return nil, err
		}
		if err := service.clearSnapshot(ctx); err != nil {
			return nil, err
		}
		service.Hub.Publish(eventFor("leaderboard", "changed", nil))
	case "prepare", "reveal":
		// Show or hide the waiting scene. Nobody loses progress; the challenges only disappear from view while it is on.
		if _, err := service.Store.Pool.Exec(ctx, `UPDATE round_state SET preparing = $2 WHERE round = $1`, round, action == "prepare"); err != nil {
			return nil, err
		}
	case "freeze", "unfreeze":
		if action == "freeze" {
			if err := service.storeSnapshot(ctx); err != nil {
				return nil, err
			}
		}
		if _, err := service.Store.Pool.Exec(ctx, `UPDATE round_state SET frozen = $2 WHERE round = $1`, round, action == "freeze"); err != nil {
			return nil, err
		}
		if action == "unfreeze" {
			if err := service.clearSnapshot(ctx); err != nil {
				return nil, err
			}
		}
		service.Hub.Publish(eventFor("leaderboard", "changed", nil))
	default:
		change, known := transitions[action]
		if !known {
			return nil, ErrInvalid
		}
		tag, err := service.Store.Pool.Exec(ctx, `
			UPDATE round_state SET status = $3,
			    started_at = CASE WHEN $3 = 'running' AND started_at IS NULL THEN now() ELSE started_at END,
			    ended_at = CASE WHEN $3 = 'ended' THEN now() ELSE ended_at END,
			    paused_seconds = CASE WHEN $2 = 'paused' AND $3 = 'running' AND paused_at IS NOT NULL
			                          THEN paused_seconds + floor(extract(epoch FROM now() - paused_at))::int ELSE paused_seconds END,
			    paused_at = CASE WHEN $3 = 'paused' THEN now() ELSE NULL END
			WHERE round = $1 AND ($2 = '' OR status = $2) AND status <> 'ended'`, round, change[0], change[1])
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, ErrConflict
		}
	}
	service.forgetRoundStatus()
	service.Audit(ctx, adminID, "round."+action, itoa(round), nil)
	states, err := service.RoundStates(ctx)
	if err != nil {
		return nil, err
	}
	service.Hub.Publish(eventFor("all", "round", map[string]any{"round": round, "action": action}))
	for _, state := range states {
		if state.Round == round {
			return &state, nil
		}
	}

	return nil, ErrNotFound
}

// TeamEdit is what an organiser may correct on a team: its name, the leader's login email, and each member's details. Fields
// left empty are not changed.
type TeamEdit struct {
	Name        string
	LeaderEmail string
	Members     []Member // matched to existing members by ID
}

// UpdateTeam corrects a team's details, for a typo in the leader email, a changed phone number or a swapped teammate. If the team
// has not confirmed its email yet and the leader email changed, a new code goes to the corrected address.
func (service *Service) UpdateTeam(ctx context.Context, adminID string, teamID string, edit TeamEdit) (*Team, error) {
	problems := FieldErrors{}
	name := strings.TrimSpace(edit.Name)
	if name != "" && (len(name) < 2 || len(name) > 60) {
		problems["teamName"] = "Use 2 to 60 characters."
	}
	leaderEmail := strings.TrimSpace(edit.LeaderEmail)
	if leaderEmail != "" {
		if parsed, err := mailparse(leaderEmail); err != nil || parsed != leaderEmail {
			problems["email"] = "Enter a valid email address."
		}
	}
	for index := range edit.Members {
		member := &edit.Members[index]
		prefix := "members." + itoa(index) + "."
		member.Name, member.Email, member.University = strings.TrimSpace(member.Name), strings.TrimSpace(member.Email), strings.TrimSpace(member.University)
		member.Phone = phoneSeparators.Replace(strings.TrimSpace(member.Phone))
		if member.Name == "" || len(member.Name) > 100 {
			problems[prefix+"name"] = "Enter a full name."
		}
		if parsed, err := mailparse(member.Email); err != nil || parsed != member.Email {
			problems[prefix+"email"] = "Enter a valid email address."
		}
		if member.University == "" || len(member.University) > 120 {
			problems[prefix+"university"] = "Enter the university."
		}
		if member.Year < 1 || member.Year > 4 {
			problems[prefix+"year"] = "Pick a year of study, 1 to 4."
		}
		if !phonePattern.MatchString(member.Phone) {
			problems[prefix+"phone"] = "Enter a phone number with 9 to 15 digits."
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}

	team := &Team{}
	emailChanged := false
	err := service.Store.InTx(ctx, func(tx pgx.Tx) error {
		var oldEmail string
		if err := tx.QueryRow(ctx, `SELECT leader_email FROM teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&oldEmail); err != nil {
			return err
		}
		if leaderEmail == "" {
			leaderEmail = oldEmail
		}
		emailChanged = !strings.EqualFold(oldEmail, leaderEmail)
		if err := tx.QueryRow(ctx, `UPDATE teams SET name = coalesce(nullif($2, ''), name), leader_email = $3 WHERE id = $1 RETURNING id::text, name, leader_email, status`, teamID, name, leaderEmail).Scan(&team.ID, &team.Name, &team.Email, &team.Status); err != nil {
			return err
		}
		if emailChanged {
			if _, err := tx.Exec(ctx, `UPDATE members SET email = $2 WHERE team_id = $1 AND is_leader`, teamID, leaderEmail); err != nil {
				return err
			}
			// Codes sent to the old address are worthless now, and the new address must not wait out their cooldown.
			if _, err := tx.Exec(ctx, `DELETE FROM email_verifications WHERE team_id = $1`, teamID); err != nil {
				return err
			}
		}
		for _, member := range edit.Members {
			// The leader's member email always follows the login email.
			email := member.Email
			var isLeader bool
			if err := tx.QueryRow(ctx, `SELECT is_leader FROM members WHERE id = $1 AND team_id = $2`, member.ID, teamID).Scan(&isLeader); err != nil {
				return err
			}
			if isLeader {
				email = leaderEmail
			}
			if _, err := tx.Exec(ctx, `UPDATE members SET name = $3, email = $4, university = $5, year = $6, phone = $7 WHERE id = $1 AND team_id = $2`,
				member.ID, teamID, member.Name, email, member.University, member.Year, member.Phone); err != nil {
				return err
			}
		}

		return nil
	})
	var pgError *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, ErrNotFound
	case errors.As(err, &pgError) && pgError.Code == "23505" && strings.Contains(pgError.ConstraintName, "teams_name"):
		return nil, FieldErrors{"teamName": "That team name is taken."}
	case errors.As(err, &pgError) && pgError.Code == "23505":
		return nil, FieldErrors{"email": "That email is already on another team."}
	case err != nil:
		return nil, err
	}
	service.Audit(ctx, adminID, "team.edit", teamID, map[string]any{"emailChanged": emailChanged})
	if emailChanged && team.Status == "pending" {
		if err := service.SendVerificationCode(ctx, team.Email); err != nil {
			slog.Error("could not send the verification code", "team", team.ID, "error", err)
		}
	}

	return team, nil
}

// DeleteTeam removes a team and everything that hangs off it, but only while it has no points or progress. A team that has
// played must be disqualified instead, so the scoring record stays whole.
func (service *Service) DeleteTeam(ctx context.Context, adminID string, teamID string) error {
	var name string
	if err := service.Store.Pool.QueryRow(ctx, `SELECT name FROM teams WHERE id = $1`, teamID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := service.Store.Pool.Exec(ctx, `DELETE FROM teams WHERE id = $1`, teamID); err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23503" {
			return ErrConflict
		}
		return err
	}
	service.Audit(ctx, adminID, "team.delete", teamID, map[string]any{"name": name})

	return nil
}

func mailparse(address string) (string, error) {
	parsed, err := netmail.ParseAddress(address)
	if err != nil {
		return "", err
	}

	return parsed.Address, nil
}
