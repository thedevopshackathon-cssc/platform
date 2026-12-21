package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
)

type memberJSON struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	University string `json:"university"`
	Year       int    `json:"year"`
	Phone      string `json:"phone,omitempty"`
	IsLeader   bool   `json:"isLeader,omitempty"`
}

type teamJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (server *Server) register(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	if !server.registerLimit.Allow(server.clientAddress(r)) {
		w.Header().Set("Retry-After", "10")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	var body struct {
		TeamName string       `json:"teamName"`
		Email    string       `json:"email"`
		Password string       `json:"password"`
		Members  []memberJSON `json:"members"`
		Consent  bool         `json:"consent"`
	}
	if !decode(w, r, &body) {
		return
	}
	input := play.RegisterInput{TeamName: body.TeamName, Email: body.Email, Password: body.Password, Consent: body.Consent}
	for _, member := range body.Members {
		input.Members = append(input.Members, play.Member{Name: member.Name, Email: member.Email, University: member.University, Year: member.Year, Phone: member.Phone})
	}
	team, err := server.Play.Register(r.Context(), input)
	if errors.Is(err, play.ErrRegistrationClosed) {
		writeProblem(w, http.StatusForbidden, "registration_closed", "Registration is not open right now.", nil)
		return
	}
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, teamJSON{ID: team.ID, Name: team.Name, Status: team.Status})
}

// verifyEmail checks the 6 digit code from the registration email and approves the team.
func (server *Server) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !server.verifyLimit.Allow(server.clientAddress(r)) {
		w.Header().Set("Retry-After", "3")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	err := server.Play.VerifyEmail(r.Context(), body.Email, body.Code)
	switch {
	case errors.Is(err, play.ErrBadCode):
		writeProblem(w, http.StatusUnprocessableEntity, "bad_code", "That code is wrong or has expired.", nil)
	case errors.Is(err, play.ErrCodeLocked):
		writeProblem(w, http.StatusUnprocessableEntity, "code_locked", "Too many wrong codes. Ask for a new code.", nil)
	case errors.Is(err, play.ErrRegistrationFull):
		writeProblem(w, http.StatusConflict, "event_full", "The event has reached its team limit. Message the organisers.", nil)
	case err != nil:
		server.fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"verified": true})
	}
}

// resendCode emails a new code. It always answers the same way, so it cannot be used to find out which emails are registered.
func (server *Server) resendCode(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !server.resendLimit.Allow(server.clientAddress(r)) {
		w.Header().Set("Retry-After", "20")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	if err := server.Play.SendVerificationCode(r.Context(), body.Email); err != nil {
		server.mailFailure(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"sent": true})
}

// mailFailure answers a request whose email could not be queued. The busy answer is the same for everyone, so it does not
// reveal anything about one address; any other error is logged and hidden behind the usual accepted answer.
func (server *Server) mailFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, play.ErrMailBusy) {
		w.Header().Set("Retry-After", "300")
		writeProblem(w, http.StatusServiceUnavailable, "mail_busy", "Many people are signing up right now. Try again in a few minutes.", nil)
		return
	}
	server.Logger.Error("could not send an email", "error", err)
	writeJSON(w, http.StatusAccepted, map[string]any{"sent": true})
}

// forgotPassword emails a reset code to an approved team's leader. It always answers the same way.
func (server *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !server.resendLimit.Allow("forgot:" + server.clientAddress(r)) {
		w.Header().Set("Retry-After", "10")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	if err := server.Play.SendResetCode(r.Context(), body.Email); err != nil {
		server.mailFailure(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"sent": true})
}

// resetPassword sets a new password when the emailed code is right and ends every login of the team.
func (server *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	var body struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"newPassword"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !server.verifyLimit.Allow("reset:" + server.clientAddress(r)) {
		w.Header().Set("Retry-After", "3")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	err := server.Play.ResetPassword(r.Context(), body.Email, body.Code, body.NewPassword)
	switch {
	case errors.Is(err, play.ErrBadCode):
		writeProblem(w, http.StatusUnprocessableEntity, "bad_code", "That code is wrong or has expired.", nil)
	case errors.Is(err, play.ErrCodeLocked):
		writeProblem(w, http.StatusUnprocessableEntity, "code_locked", "Too many wrong codes. Ask for a new code.", nil)
	case err != nil:
		server.fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"reset": true})
	}
}

type loginBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (server *Server) login(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	var body loginBody
	if !decode(w, r, &body) {
		return
	}
	if !server.loginByAddress.Allow(server.clientAddress(r)) || !server.loginByEmail.Allow(server.clientAddress(r)+"|"+strings.ToLower(body.Email)) {
		w.Header().Set("Retry-After", "6")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	team, err := server.Play.Login(r.Context(), body.Email, body.Password)
	switch {
	case errors.Is(err, play.ErrBadLogin):
		writeProblem(w, http.StatusUnauthorized, "bad_login", "Wrong email or password.", nil)
		return
	case errors.Is(err, play.ErrTeamPending):
		writeProblem(w, http.StatusForbidden, "email_not_verified", "Verify your email first. Enter the 6 digit code we sent you.", nil)
		return
	case errors.Is(err, play.ErrTeamRejected):
		writeProblem(w, http.StatusForbidden, "team_rejected", "Your team registration was not approved.", nil)
		return
	case errors.Is(err, play.ErrTeamBanned):
		writeProblem(w, http.StatusForbidden, "team_disqualified", "Your team has been disqualified.", nil)
		return
	case err != nil:
		server.fail(w, r, err)
		return
	}
	token, expires, err := server.Play.Sessions.Create(r.Context(), auth.KindTeam, team.ID)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	server.setCookie(w, teamCookie, token, expires)
	session, _ := server.Play.Sessions.Lookup(r.Context(), auth.KindTeam, token)
	server.writeMe(w, r, &teamContext{Team: team, Session: session}, http.StatusOK)
}

func (server *Server) logout(w http.ResponseWriter, r *http.Request) {
	for _, name := range []string{teamCookie, adminCookie} {
		if cookie, err := r.Cookie(name); err == nil {
			_ = server.Play.Sessions.Delete(r.Context(), cookie.Value)
			server.clearCookie(w, name)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (server *Server) me(w http.ResponseWriter, r *http.Request, current *teamContext) {
	server.writeMe(w, r, current, http.StatusOK)
}

func (server *Server) writeMe(w http.ResponseWriter, r *http.Request, current *teamContext, status int) {
	members, err := server.Play.Members(r.Context(), current.Team.ID)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	standing, err := server.Play.StandingOf(r.Context(), current.Team.ID)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	var mustChange bool
	var loginEmail string
	_ = server.Play.Store.Pool.QueryRow(r.Context(), `SELECT must_change_password, leader_email FROM teams WHERE id = $1`, current.Team.ID).Scan(&mustChange, &loginEmail)

	list := make([]memberJSON, 0, len(members))
	for _, member := range members {
		list = append(list, memberJSON{ID: member.ID, Name: member.Name, Email: member.Email, University: member.University, Year: member.Year, Phone: member.Phone, IsLeader: member.IsLeader})
	}
	var rank any
	if standing.Rank > 0 {
		rank = standing.Rank
	}
	writeJSON(w, status, map[string]any{
		"team":               teamJSON{ID: current.Team.ID, Name: current.Team.Name, Status: current.Team.Status},
		"members":            list,
		"csrfToken":          server.Play.Sessions.CSRFToken(current.Session),
		"mustChangePassword": mustChange,
		"loginEmail":         loginEmail,
		"totalPoints":        standing.Points,
		"rank":               rank,
	})
}

func (server *Server) changePassword(w http.ResponseWriter, r *http.Request, current *teamContext) {
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := server.Play.ChangePassword(r.Context(), current.Team.ID, body.CurrentPassword, body.NewPassword); err != nil {
		server.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- admin login

func (server *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if !server.sameOrigin(r) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused.", nil)
		return
	}
	var body loginBody
	if !decode(w, r, &body) {
		return
	}
	if !server.loginByAddress.Allow("admin:"+server.clientAddress(r)) || !server.loginByEmail.Allow("admin:"+server.clientAddress(r)+"|"+strings.ToLower(body.Email)) {
		w.Header().Set("Retry-After", "6")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a moment.", nil)
		return
	}
	admin, err := server.Play.AdminLogin(r.Context(), body.Email, body.Password)
	if errors.Is(err, play.ErrBadLogin) {
		writeProblem(w, http.StatusUnauthorized, "bad_login", "Wrong email or password.", nil)
		return
	}
	if err != nil {
		server.fail(w, r, err)
		return
	}
	token, expires, err := server.Play.Sessions.Create(r.Context(), auth.KindAdmin, admin.ID)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	server.setCookie(w, adminCookie, token, expires)
	session, _ := server.Play.Sessions.Lookup(r.Context(), auth.KindAdmin, token)
	server.Play.Audit(r.Context(), admin.ID, "admin.login", admin.ID, map[string]any{"ip": server.clientAddress(r)})
	server.writeAdminMe(w, &adminContext{Admin: admin, Session: session})
}

func (server *Server) adminMe(w http.ResponseWriter, r *http.Request, current *adminContext) {
	server.writeAdminMe(w, current)
}

func (server *Server) writeAdminMe(w http.ResponseWriter, current *adminContext) {
	writeJSON(w, http.StatusOK, map[string]any{
		"id": current.Admin.ID, "email": current.Admin.Email, "role": current.Admin.Role,
		"csrfToken": server.Play.Sessions.CSRFToken(current.Session),
	})
}
