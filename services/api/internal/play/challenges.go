package play

import (
	"context"
	"errors"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5"
)

// ChallengeSummary is one row of a team's challenge list.
type ChallengeSummary struct {
	ID          string
	Title       string
	CardName    string
	Track       string
	Difficulty  string
	Points      int
	StepCount   int
	StepsPassed int
	Earned      int
	ReleasedAt  time.Time
}

// StepView is one step as a team sees it.
type StepView struct {
	N             int
	Kind          string
	Prompt        string
	Weight        int
	Options       []string
	State         string
	HintAvailable bool
	Skippable     bool
}

// ChallengeDetail is a released challenge with its steps.
type ChallengeDetail struct {
	ChallengeSummary
	Story       string
	HasTerminal bool
	Steps       []StepView
}

// requireRunning checks the team may play now: approved, the challenge is released, and the round is running.
func (service *Service) requireRunning(ctx context.Context, challengeID string, teamID string) error {
	var status string
	if err := service.Store.Pool.QueryRow(ctx, `SELECT status FROM teams WHERE id = $1`, teamID).Scan(&status); err != nil || status != "approved" {
		return ErrForbidden
	}
	released, err := service.isReleased(ctx, challengeID)
	if err != nil {
		return err
	}
	if !released {
		return ErrNotFound
	}
	var round string
	if err := service.Store.Pool.QueryRow(ctx, `SELECT status FROM round_state WHERE round = 1`).Scan(&round); err != nil {
		return err
	}
	if round != "running" {
		return ErrRoundNotRunning
	}

	return nil
}

func (service *Service) isReleased(ctx context.Context, challengeID string) (bool, error) {
	var released bool
	// While the waiting scene is on, and once the round has ended, nothing counts as released for the teams.
	err := service.Store.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM release_items WHERE round = 1 AND challenge_id = $1)
		AND NOT coalesce((SELECT preparing OR status = 'ended' FROM round_state WHERE round = 1), false)`, challengeID).Scan(&released)

	return released, err
}

// ListChallenges returns the released challenges with the team's progress. Unreleased ones do not exist for a team.
func (service *Service) ListChallenges(ctx context.Context, teamID string) ([]ChallengeSummary, error) {
	rows, err := service.Store.Pool.Query(ctx, `
		SELECT c.id, c.track, c.difficulty, c.points, c.step_count, r.released_at,
		       coalesce((SELECT count(*) FROM step_progress sp WHERE sp.team_id = $1 AND sp.challenge_id = c.id AND sp.state = 'passed'), 0)::int,
		       coalesce((SELECT sum(points) FROM score_entries se WHERE se.team_id = $1 AND se.challenge_id = c.id AND se.kind <> 'first_solver_bonus'), 0)::int
		FROM release_items ri
		JOIN releases r ON r.id = ri.release_id
		JOIN challenges c ON c.id = ri.challenge_id AND c.pack_version = 1
		WHERE ri.round = 1 AND NOT coalesce((SELECT preparing OR status = 'ended' FROM round_state WHERE round = 1), false)
		ORDER BY r.released_at, c.id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ChallengeSummary{}
	for rows.Next() {
		var item ChallengeSummary
		if err := rows.Scan(&item.ID, &item.Track, &item.Difficulty, &item.Points, &item.StepCount, &item.ReleasedAt, &item.StepsPassed, &item.Earned); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for index := range list {
		preview, err := service.Sim.Preview(list[index].ID, service.Sessions.Seed(teamID, list[index].ID))
		if err != nil {
			return nil, err
		}
		list[index].Title = preview.Title
		list[index].CardName = preview.CardName
	}

	return list, nil
}

// GetChallenge returns one released challenge with this team's seeded text and progress.
func (service *Service) GetChallenge(ctx context.Context, teamID string, challengeID string) (*ChallengeDetail, error) {
	list, err := service.ListChallenges(ctx, teamID)
	if err != nil {
		return nil, err
	}
	detail := &ChallengeDetail{HasTerminal: true}
	found := false
	for _, item := range list {
		if item.ID == challengeID {
			detail.ChallengeSummary, found = item, true
		}
	}
	if !found {
		return nil, ErrNotFound
	}

	seed := service.Sessions.Seed(teamID, challengeID)
	preview, err := service.Sim.Preview(challengeID, seed)
	if err != nil {
		return nil, err
	}
	detail.Story = preview.Story

	states := map[int]string{}
	rows, err := service.Store.Pool.Query(ctx, `SELECT step_number, state FROM step_progress WHERE team_id = $1 AND challenge_id = $2`, teamID, challengeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var number int
		var state string
		if err := rows.Scan(&number, &state); err != nil {
			return nil, err
		}
		states[number] = state
	}
	for _, step := range preview.Steps {
		state := states[step.N]
		if state == "" {
			state = "open"
		}
		detail.Steps = append(detail.Steps, StepView{
			N: step.N, Kind: step.Kind, Prompt: step.Prompt, Weight: step.Weight,
			Options: shuffled(step.Options, seed+int64(step.N)), State: state,
			HintAvailable: step.Hint != "", Skippable: step.Skippable,
		})
	}

	return detail, rows.Err()
}

// shuffled returns the options in an order that is fixed for one team and step but differs between teams.
func shuffled(options []string, seed int64) []string {
	if len(options) < 2 {
		return options
	}
	copied := append([]string(nil), options...)
	random := rand.New(rand.NewSource(seed))
	random.Shuffle(len(copied), func(left int, right int) { copied[left], copied[right] = copied[right], copied[left] })

	return copied
}

// OpenResult is what opening a challenge returns.
type OpenResult struct {
	SessionID string
	Initial   []byte
}

// Open starts (or returns) the team's machine for a challenge.
func (service *Service) Open(ctx context.Context, teamID string, challengeID string) (*OpenResult, error) {
	if err := service.requireRunning(ctx, challengeID, teamID); err != nil {
		return nil, err
	}
	if err := service.requireDriver(ctx, teamID, challengeID); err != nil {
		return nil, err
	}
	entry, session, err := service.ensureLive(ctx, teamID, challengeID)
	if err != nil {
		return nil, err
	}
	if _, err := service.Store.Pool.Exec(ctx, `INSERT INTO team_challenges (team_id, challenge_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, teamID, challengeID); err != nil {
		return nil, err
	}

	return &OpenResult{SessionID: entry.dbID, Initial: []byte(crlfText(string(session.Prompt)))}, nil
}

func crlfText(text string) string {
	out := []byte{}
	for index := 0; index < len(text); index++ {
		if text[index] == '\n' && (index == 0 || text[index-1] != '\r') {
			out = append(out, '\r')
		}
		out = append(out, text[index])
	}

	return string(out)
}

// StepState is the state of one step after Verify.
type StepState struct {
	N             int
	State         string
	PointsAwarded int
}

// VerifyOutcome is the result of pressing Verify.
type VerifyOutcome struct {
	Passed            bool
	Message           string
	Step              StepState
	ChallengeComplete bool
	TotalPoints       int
}

// Verify checks one step. It is idempotent: the same step can be verified again and again, and points are awarded once.
func (service *Service) Verify(ctx context.Context, teamID string, challengeID string, stepNumber int, answer *string) (*VerifyOutcome, error) {
	if !service.verifyLimiter.Allow(teamID) {
		return nil, ErrRateLimited
	}
	if answer != nil && len(*answer) > 500 {
		return nil, FieldErrors{"answer": "That answer is too long."}
	}
	if err := service.requireRunning(ctx, challengeID, teamID); err != nil {
		return nil, err
	}
	if err := service.requireDriver(ctx, teamID, challengeID); err != nil {
		return nil, err
	}
	// Guessing: after 12 wrong answers to one step within 5 minutes, wait for the window to pass. Real attempts are far fewer.
	if answer != nil {
		var wrong int
		if err := service.Store.Pool.QueryRow(ctx, `
			SELECT count(*) FROM verify_attempts
			WHERE team_id = $1 AND challenge_id = $2 AND step_number = $3 AND NOT passed AND answer IS NOT NULL AND created_at > now() - interval '5 minutes'`,
			teamID, challengeID, stepNumber).Scan(&wrong); err == nil && wrong >= 12 {
			return nil, ErrRateLimited
		}
	}
	// Skipping is final. Later questions often mention earlier answers, so a skipped question cannot be answered afterwards.
	var skipped bool
	if err := service.Store.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM step_progress WHERE team_id = $1 AND challenge_id = $2 AND step_number = $3 AND state = 'skipped')`, teamID, challengeID, stepNumber).Scan(&skipped); err != nil {
		return nil, err
	}
	if skipped {
		return nil, ErrStepSkipped
	}
	seed := service.Sessions.Seed(teamID, challengeID)
	preview, err := service.Sim.Preview(challengeID, seed)
	if err != nil {
		return nil, ErrNotFound
	}
	var step *struct{ weight int }
	for _, candidate := range preview.Steps {
		if candidate.N == stepNumber {
			step = &struct{ weight int }{candidate.Weight}
			if candidate.Kind == "answer" && answer == nil {
				return nil, FieldErrors{"answer": "Type or choose an answer first."}
			}
			if candidate.Kind == "do" {
				answer = nil
			}
		}
	}
	if step == nil {
		return nil, ErrNotFound
	}

	entry, _, err := service.ensureLive(ctx, teamID, challengeID)
	if err != nil {
		return nil, err
	}
	result, err := service.Sim.Verify(ctx, entry.simID, stepNumber, answer)
	if err != nil {
		return nil, err
	}

	outcome := &VerifyOutcome{Passed: result.Passed, Message: result.Message, Step: StepState{N: stepNumber, State: "open"}}
	var answerText *string
	if answer != nil {
		answerText = answer
	}

	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO verify_attempts (team_id, challenge_id, step_number, passed, answer, evidence) VALUES ($1, $2, $3, $4, $5, $6)`, teamID, challengeID, stepNumber, result.Passed, answerText, result.Evidence); err != nil {
			return err
		}
		if !result.Passed {
			_, err := tx.Exec(ctx, `INSERT INTO step_progress (team_id, challenge_id, step_number, state, attempts) VALUES ($1, $2, $3, 'open', 1) ON CONFLICT (team_id, challenge_id, step_number) DO UPDATE SET attempts = step_progress.attempts + 1, updated_at = now()`, teamID, challengeID, stepNumber)

			return err
		}
		outcome.Step.State, outcome.Step.PointsAwarded = "passed", step.weight
		// The condition stops a Check that raced a Skip from scoring.
		marked, err := tx.Exec(ctx, `INSERT INTO step_progress (team_id, challenge_id, step_number, state, attempts) VALUES ($1, $2, $3, 'passed', 1) ON CONFLICT (team_id, challenge_id, step_number) DO UPDATE SET state = 'passed', attempts = step_progress.attempts + 1, updated_at = now() WHERE step_progress.state <> 'skipped'`, teamID, challengeID, stepNumber)
		if err != nil {
			return err
		}
		if marked.RowsAffected() == 0 {
			return ErrStepSkipped
		}
		// The unique index on (team, challenge, step, kind) makes this award happen once, however often Verify runs.
		if _, err := tx.Exec(ctx, `INSERT INTO score_entries (team_id, challenge_id, step_number, kind, points, reason) VALUES ($1, $2, $3, 'step_award', $4, 'step passed') ON CONFLICT DO NOTHING`, teamID, challengeID, stepNumber, step.weight); err != nil {
			return err
		}
		var passed, total int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM step_progress WHERE team_id = $1 AND challenge_id = $2 AND state = 'passed'), (SELECT step_count FROM challenges WHERE id = $2 AND pack_version = 1)`, teamID, challengeID).Scan(&passed, &total); err != nil {
			return err
		}
		if passed >= total {
			outcome.ChallengeComplete = true
			if _, err := tx.Exec(ctx, `UPDATE team_challenges SET completed_at = coalesce(completed_at, now()) WHERE team_id = $1 AND challenge_id = $2`, teamID, challengeID); err != nil {
				return err
			}
			if err := service.awardFirstSolverBonus(ctx, tx, teamID, challengeID); err != nil {
				return err
			}
		}

		return tx.QueryRow(ctx, `SELECT coalesce(sum(points), 0)::int FROM score_entries WHERE team_id = $1`, teamID).Scan(&outcome.TotalPoints)
	})
	if err != nil {
		return nil, err
	}
	if result.Passed {
		service.publishScore(teamID)
	}
	if !result.Passed {
		standing, _ := service.StandingOf(ctx, teamID)
		outcome.TotalPoints = standing.Points
	}

	return outcome, nil
}

// Skip gives up on one step for good: no points for it, and the next step opens. A step that is already passed stays passed.
func (service *Service) Skip(ctx context.Context, teamID string, challengeID string, stepNumber int) (*StepState, error) {
	if err := service.requireRunning(ctx, challengeID, teamID); err != nil {
		return nil, err
	}
	if err := service.requireDriver(ctx, teamID, challengeID); err != nil {
		return nil, err
	}
	preview, err := service.Sim.Preview(challengeID, service.Sessions.Seed(teamID, challengeID))
	if err != nil {
		return nil, ErrNotFound
	}
	found := false
	for _, candidate := range preview.Steps {
		if candidate.N == stepNumber {
			found = true
		}
	}
	if !found {
		return nil, ErrNotFound
	}

	var state string
	err = service.Store.Pool.QueryRow(ctx, `
		INSERT INTO step_progress (team_id, challenge_id, step_number, state, attempts) VALUES ($1, $2, $3, 'skipped', 0)
		ON CONFLICT (team_id, challenge_id, step_number) DO UPDATE SET state = CASE WHEN step_progress.state = 'passed' THEN 'passed' ELSE 'skipped' END, updated_at = now()
		RETURNING state`, teamID, challengeID, stepNumber).Scan(&state)
	if err != nil {
		return nil, err
	}
	if state == "passed" {
		return nil, ErrConflict
	}

	return &StepState{N: stepNumber, State: state}, nil
}

// LeaderboardRow is one line of the leaderboard.
type LeaderboardRow struct {
	Rank      int
	TeamName  string
	Points    int
	ReachedAt time.Time
	Solved    int
	// The leader's university, shown under the team name.
	University string
}

// Leaderboard returns the standings people see. While the board is frozen that is the copy saved at freeze time.
func (service *Service) Leaderboard(ctx context.Context) ([]LeaderboardRow, error) {
	if rows, frozen, err := service.frozenSnapshot(ctx); err != nil {
		return nil, err
	} else if frozen {
		return rows, nil
	}

	return service.liveLeaderboard(ctx)
}

// liveLeaderboard returns the real standings: total points, then the earliest time a team reached its total.
func (service *Service) liveLeaderboard(ctx context.Context) ([]LeaderboardRow, error) {
	rows, err := service.Store.Pool.Query(ctx, `
		SELECT l.rank::int, l.team_name, l.total_points, l.reached_at,
		       (SELECT count(*) FROM team_challenges tc WHERE tc.team_id = l.team_id AND tc.completed_at IS NOT NULL)::int,
		       coalesce((SELECT m.university FROM members m WHERE m.team_id = l.team_id AND m.is_leader), '')
		FROM leaderboard l ORDER BY l.rank, l.team_name LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []LeaderboardRow{}
	for rows.Next() {
		var row LeaderboardRow
		if err := rows.Scan(&row.Rank, &row.TeamName, &row.Points, &row.ReachedAt, &row.Solved, &row.University); err != nil {
			return nil, err
		}
		list = append(list, row)
	}

	return list, rows.Err()
}

// publishScore tells viewers that standings changed.
func (service *Service) publishScore(teamID string) {
	service.Hub.Publish(eventFor("leaderboard", "changed", nil))
	service.Hub.Publish(eventFor("team:"+teamID, "score", nil))
}

var _ = errors.Is
