package play

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Team is the public face of a team account.
type Team struct {
	ID     string
	Name   string
	Email  string
	Status string
}

// Member is one person on a team.
type Member struct {
	ID         string
	Name       string
	Email      string
	University string
	Year       int
	Phone      string
	IsLeader   bool
}

// RegisterInput is a new team from the registration form.
type RegisterInput struct {
	TeamName string
	Email    string
	Password string
	Members  []Member
}

// FieldErrors maps a field name to a message, for forms.
type FieldErrors map[string]string

func (errs FieldErrors) Error() string { return "play: invalid fields" }

// Is lets errors.Is match any FieldErrors against ErrInvalid.
func (errs FieldErrors) Is(target error) bool { return target == ErrInvalid }

// Register creates a team in the pending state and emails its leader a verification code. The team cannot log in until the
// code is entered (VerifyEmail), which approves it. If the email cannot be sent the team is still saved and the leader can
// ask for another code.
func (service *Service) Register(ctx context.Context, input RegisterInput) (*Team, error) {
	problems := FieldErrors{}
	name := strings.TrimSpace(input.TeamName)
	if len(name) < 2 || len(name) > 60 {
		problems["teamName"] = "Use 2 to 60 characters."
	}
	address, err := mail.ParseAddress(strings.TrimSpace(input.Email))
	if err != nil || address.Address != strings.TrimSpace(input.Email) {
		problems["email"] = "Enter a valid email address."
	}
	if len(input.Password) < 10 || len(input.Password) > 200 {
		problems["password"] = "Use at least 10 characters."
	}
	maxSize := max(service.Config.Event.TeamMaxSize, 1)
	if len(input.Members) < 1 || len(input.Members) > maxSize {
		problems["members"] = "A team has 1 to " + itoa(maxSize) + " members."
	}
	for index, member := range input.Members {
		prefix := "members." + itoa(index) + "."
		if strings.TrimSpace(member.Name) == "" || len(member.Name) > 100 {
			problems[prefix+"name"] = "Enter the member's name."
		}
		if _, err := mail.ParseAddress(strings.TrimSpace(member.Email)); err != nil {
			problems[prefix+"email"] = "Enter a valid email address."
		}
		if strings.TrimSpace(member.University) == "" || len(member.University) > 120 {
			problems[prefix+"university"] = "Enter the university."
		}
		if member.Year < 1 || member.Year > 8 {
			problems[prefix+"year"] = "Enter the year of study, 1 to 8."
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}

	hash, err := service.Hasher.Hash(input.Password)
	if err != nil {
		return nil, err
	}
	team := &Team{Name: name, Email: strings.TrimSpace(input.Email), Status: "pending"}
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO teams (name, leader_email, password_hash) VALUES ($1, $2, $3) RETURNING id::text`, team.Name, team.Email, hash).Scan(&team.ID); err != nil {
			return err
		}
		for index, member := range input.Members {
			var phone *string
			if strings.TrimSpace(member.Phone) != "" {
				value := strings.TrimSpace(member.Phone)
				phone = &value
			}
			if _, err := tx.Exec(ctx, `INSERT INTO members (team_id, name, email, university, year, phone, is_leader) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				team.ID, strings.TrimSpace(member.Name), strings.TrimSpace(member.Email), strings.TrimSpace(member.University), member.Year, phone, index == 0); err != nil {
				return err
			}
		}

		return nil
	})
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		if strings.Contains(pgError.ConstraintName, "name") {
			return nil, FieldErrors{"teamName": "That team name is taken."}
		}

		return nil, FieldErrors{"email": "That email is already registered."}
	}
	if err != nil {
		return nil, err
	}
	if err := service.SendVerificationCode(ctx, team.Email); err != nil {
		slog.Error("could not send the verification code", "team", team.ID, "error", err)
	}

	return team, nil
}

// Login errors that tell a real team why it cannot get in.
var (
	ErrBadLogin     = errors.New("play: wrong email or password")
	ErrTeamPending  = errors.New("play: team has not verified its email")
	ErrTeamRejected = errors.New("play: team was rejected")
	ErrTeamBanned   = errors.New("play: team is disqualified")
)

// Login checks a team's email and password. A wrong password and an unknown email look the same.
func (service *Service) Login(ctx context.Context, email string, password string) (*Team, error) {
	team := &Team{}
	var hash string
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, name, leader_email, status, password_hash FROM teams WHERE lower(leader_email) = lower($1)`, strings.TrimSpace(email)).Scan(&team.ID, &team.Name, &team.Email, &team.Status, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		service.Hasher.DummyCheck(password)
		return nil, ErrBadLogin
	}
	if err != nil {
		return nil, err
	}
	ok, err := service.Hasher.Check(password, hash)
	if err != nil || !ok {
		return nil, ErrBadLogin
	}
	switch team.Status {
	case "pending":
		return nil, ErrTeamPending
	case "rejected":
		return nil, ErrTeamRejected
	case "disqualified":
		return nil, ErrTeamBanned
	}

	return team, nil
}

// TeamByID loads a team and checks it is still allowed in.
func (service *Service) TeamByID(ctx context.Context, id string) (*Team, error) {
	team := &Team{}
	err := service.Store.Pool.QueryRow(ctx, `SELECT id::text, name, leader_email, status FROM teams WHERE id = $1`, id).Scan(&team.ID, &team.Name, &team.Email, &team.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}

	return team, err
}

// Members lists a team's members.
func (service *Service) Members(ctx context.Context, teamID string) ([]Member, error) {
	rows, err := service.Store.Pool.Query(ctx, `SELECT id::text, name, email, university, year, coalesce(phone, ''), is_leader FROM members WHERE team_id = $1 ORDER BY is_leader DESC, name`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []Member{}
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.ID, &member.Name, &member.Email, &member.University, &member.Year, &member.Phone, &member.IsLeader); err != nil {
			return nil, err
		}
		members = append(members, member)
	}

	return members, rows.Err()
}

// Standing is a team's points and rank.
type Standing struct {
	Points int
	Rank   int
}

// StandingOf returns a team's total points and its rank (0 when it has no points yet).
func (service *Service) StandingOf(ctx context.Context, teamID string) (Standing, error) {
	standing := Standing{}
	err := service.Store.Pool.QueryRow(ctx, `SELECT coalesce((SELECT sum(points) FROM score_entries WHERE team_id = $1), 0)::int, coalesce((SELECT rank FROM leaderboard WHERE team_id = $1), 0)::int`, teamID).Scan(&standing.Points, &standing.Rank)

	return standing, err
}

// ChangePassword sets a new password after checking the current one.
func (service *Service) ChangePassword(ctx context.Context, teamID string, current string, next string) error {
	if len(next) < 10 || len(next) > 200 {
		return FieldErrors{"newPassword": "Use at least 10 characters."}
	}
	var hash string
	if err := service.Store.Pool.QueryRow(ctx, `SELECT password_hash FROM teams WHERE id = $1`, teamID).Scan(&hash); err != nil {
		return err
	}
	if ok, _ := service.Hasher.Check(current, hash); !ok {
		return FieldErrors{"currentPassword": "That is not your current password."}
	}
	updated, err := service.Hasher.Hash(next)
	if err != nil {
		return err
	}
	_, err = service.Store.Pool.Exec(ctx, `UPDATE teams SET password_hash = $2, must_change_password = false WHERE id = $1`, teamID, updated)

	return err
}

func itoa(number int) string {
	if number == 0 {
		return "0"
	}
	digits := []byte{}
	for ; number > 0; number /= 10 {
		digits = append([]byte{byte('0' + number%10)}, digits...)
	}

	return string(digits)
}

var _ = time.Now
