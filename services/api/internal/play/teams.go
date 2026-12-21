package play

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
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

// RegisterInput is a new team from the registration form. Members lists everyone, the leader first; the leader's email is always
// the login email, whatever the form sent.
type RegisterInput struct {
	TeamName string
	Email    string
	Password string
	Members  []Member
	// Consent is the leader's confirmation that every member has seen the privacy notice and agrees to it.
	Consent bool
}

// FieldErrors maps a field name to a message, for forms.
type FieldErrors map[string]string

func (errs FieldErrors) Error() string { return "play: invalid fields" }

// Is lets errors.Is match any FieldErrors against ErrInvalid.
func (errs FieldErrors) Is(target error) bool { return target == ErrInvalid }

// ErrRegistrationClosed means organisers have not opened registration (or have closed it again).
var ErrRegistrationClosed = errors.New("play: registration is closed")

// phoneDigits are the characters people type inside a phone number besides the digits themselves.
var phoneSeparators = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")

// phonePattern accepts an optional plus and 9 to 15 digits, which covers Sri Lankan numbers written either way.
var phonePattern = regexp.MustCompile(`^\+?[0-9]{9,15}$`)

// RegistrationOpen reports whether teams may register now. It starts closed and an organiser opens it.
func (service *Service) RegistrationOpen(ctx context.Context) (bool, error) {
	var value string
	err := service.Store.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key = 'registration_open'`).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	return value == "true", err
}

// SetRegistrationOpen opens or closes registration and writes it to the audit log.
func (service *Service) SetRegistrationOpen(ctx context.Context, adminID string, open bool) error {
	value := "false"
	if open {
		value = "true"
	}
	if _, err := service.Store.Pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ('registration_open', $1) ON CONFLICT (key) DO UPDATE SET value = $1, updated_at = now()`, value); err != nil {
		return err
	}
	service.Audit(ctx, adminID, "registration."+map[bool]string{true: "open", false: "close"}[open], "", nil)

	return nil
}

// Register creates a team in the pending state and emails its leader a verification code. The team cannot log in until the
// code is entered (VerifyEmail), which approves it. If the email cannot be sent the team is still saved and the leader can
// ask for another code. A fresh registration replaces any team that has not confirmed its email yet and shares its name, its
// leader email or one of its member emails, so nobody can hold a name or an address hostage by registering it first.
func (service *Service) Register(ctx context.Context, input RegisterInput) (*Team, error) {
	open, err := service.RegistrationOpen(ctx)
	if err != nil {
		return nil, err
	}
	if !open {
		return nil, ErrRegistrationClosed
	}

	problems := FieldErrors{}
	name := strings.TrimSpace(input.TeamName)
	if len(name) < 2 || len(name) > 60 {
		problems["teamName"] = "Use 2 to 60 characters."
	}
	leaderEmail := strings.TrimSpace(input.Email)
	address, err := mail.ParseAddress(leaderEmail)
	if err != nil || address.Address != leaderEmail {
		problems["email"] = "Enter a valid email address."
	}
	if len(input.Password) < 10 || len(input.Password) > 200 {
		problems["password"] = "Use at least 10 characters."
	}
	if !input.Consent {
		problems["consent"] = "Tick the box to confirm your whole team has read the privacy notice and the rules."
	}
	minSize := max(service.Config.Event.TeamMinSize, 1)
	maxSize := max(service.Config.Event.TeamMaxSize, minSize)
	if len(input.Members) < minSize || len(input.Members) > maxSize {
		problems["members"] = "A team has " + itoa(minSize) + " to " + itoa(maxSize) + " people: the leader and " + itoa(minSize-1) + " to " + itoa(maxSize-1) + " teammates."
	}
	seen := map[string]int{}
	emails := []string{}
	for index := range input.Members {
		member := &input.Members[index]
		prefix := "members." + itoa(index) + "."
		// The leader is the person who logs in, so their member email is the login email.
		if index == 0 {
			member.Email = leaderEmail
		}
		member.Email = strings.TrimSpace(member.Email)
		if strings.TrimSpace(member.Name) == "" || len(member.Name) > 100 {
			problems[prefix+"name"] = "Enter a full name."
		}
		if index > 0 {
			if parsed, err := mail.ParseAddress(member.Email); err != nil || parsed.Address != member.Email {
				problems[prefix+"email"] = "Enter a valid email address."
			}
		}
		if member.Email != "" {
			key := strings.ToLower(member.Email)
			if _, again := seen[key]; again {
				problems[prefix+"email"] = "Each person needs a different email."
			}
			seen[key] = index
			emails = append(emails, key)
		}
		if strings.TrimSpace(member.University) == "" || len(member.University) > 120 {
			problems[prefix+"university"] = "Enter the university."
		}
		if member.Year < 1 || member.Year > 8 {
			problems[prefix+"year"] = "Enter the year of study, 1 to 8."
		}
		member.Phone = phoneSeparators.Replace(strings.TrimSpace(member.Phone))
		if !phonePattern.MatchString(member.Phone) {
			problems[prefix+"phone"] = "Enter a phone number with 9 to 15 digits."
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}

	hash, err := service.Hasher.Hash(input.Password)
	if err != nil {
		return nil, err
	}
	team := &Team{Name: name, Email: leaderEmail, Status: "pending"}
	err = service.Store.InTx(ctx, func(tx pgx.Tx) error {
		// One registration at a time, so two replacements cannot cross each other.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7002)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM teams WHERE status = 'pending' AND (
				lower(leader_email) = lower($1) OR lower(name) = lower($2)
				OR id IN (SELECT team_id FROM members WHERE lower(email) = ANY($3))
				OR created_at < now() - interval '24 hours')`, leaderEmail, name, emails); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO teams (name, leader_email, password_hash, consented_at) VALUES ($1, $2, $3, now()) RETURNING id::text`, team.Name, team.Email, hash).Scan(&team.ID); err != nil {
			return err
		}
		for index, member := range input.Members {
			if _, err := tx.Exec(ctx, `INSERT INTO members (team_id, name, email, university, year, phone, is_leader) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				team.ID, strings.TrimSpace(member.Name), member.Email, strings.TrimSpace(member.University), member.Year, member.Phone, index == 0); err != nil {
				return err
			}
		}

		return nil
	})
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		switch {
		case strings.Contains(pgError.ConstraintName, "teams_name"):
			return nil, FieldErrors{"teamName": "That team name is taken."}
		case strings.Contains(pgError.ConstraintName, "members_email"):
			return nil, service.memberEmailTaken(ctx, emails)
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

// memberEmailTaken names the member emails that already belong to another team, as form errors.
func (service *Service) memberEmailTaken(ctx context.Context, emails []string) error {
	problems := FieldErrors{}
	rows, err := service.Store.Pool.Query(ctx, `SELECT lower(email) FROM members WHERE lower(email) = ANY($1)`, emails)
	if err != nil {
		return FieldErrors{"members": "One of the emails is already on another team."}
	}
	defer rows.Close()
	taken := map[string]bool{}
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err == nil {
			taken[email] = true
		}
	}
	for index, email := range emails {
		if taken[email] {
			field := "members." + itoa(index) + ".email"
			if index == 0 {
				field = "email"
			}
			problems[field] = "That email is already on a registered team."
		}
	}
	if len(problems) == 0 {
		problems["members"] = "One of the emails is already on another team."
	}

	return problems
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
	if errors.Is(err, auth.ErrBusy) {
		return nil, err
	}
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
