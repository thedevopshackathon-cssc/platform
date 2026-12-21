package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
)

type playRound = play.RoundState

func jsonString(value any) (string, error) {
	body, err := json.Marshal(value)
	return string(body), err
}

func containsFold(text string, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(part))
}

func (server *Server) adminTeams(w http.ResponseWriter, r *http.Request, _ *adminContext) {
	teams, err := server.Play.ListTeams(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		server.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(teams))
	for _, team := range teams {
		members := make([]memberJSON, 0, len(team.Members))
		for _, member := range team.Members {
			members = append(members, memberJSON{ID: member.ID, Name: member.Name, Email: member.Email, University: member.University, Year: member.Year, Phone: member.Phone, IsLeader: member.IsLeader})
		}
		out = append(out, map[string]any{"id": team.ID, "name": team.Name, "status": team.Status, "leaderEmail": team.Email, "members": members, "totalPoints": team.Points, "createdAt": team.CreatedAt, "round2Eligible": false})
	}
	writeJSON(w, http.StatusOK, out)
}

func (server *Server) adminTeamAction(w http.ResponseWriter, r *http.Request, current *adminContext) {
	action := r.PathValue("action")
	switch action {
	case "reset-password":
		team, temporary, err := server.Play.ResetTeamPassword(r.Context(), current.Admin.ID, r.PathValue("id"))
		if err != nil {
			server.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"team": teamJSON{ID: team.ID, Name: team.Name, Status: team.Status}, "temporaryPassword": temporary})
		return
	case "reset-progress":
		team, err := server.Play.ResetTeamMachines(r.Context(), current.Admin.ID, r.PathValue("id"))
		if err != nil {
			server.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"team": teamJSON{ID: team.ID, Name: team.Name, Status: team.Status}})
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !decode(w, r, &body) {
		return
	}
	team, err := server.Play.TeamAction(r.Context(), current.Admin.ID, r.PathValue("id"), action, body.Reason)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"team": teamJSON{ID: team.ID, Name: team.Name, Status: team.Status}})
}

func (server *Server) adminChallenges(w http.ResponseWriter, r *http.Request, _ *adminContext) {
	round, _ := strconv.Atoi(r.URL.Query().Get("round"))
	if round == 0 {
		round = 1
	}
	list, err := server.Play.AdminChallenges(r.Context(), round)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		out = append(out, map[string]any{"id": item.ID, "title": item.Title, "track": item.Track, "difficulty": item.Difficulty, "points": item.Points, "stepCount": item.StepCount, "released": item.Released, "releasedAt": item.ReleasedAt, "teamsOpened": item.TeamsOpened, "teamsSolved": item.TeamsSolved})
	}
	writeJSON(w, http.StatusOK, out)
}

func (server *Server) adminReleases(w http.ResponseWriter, r *http.Request, _ *adminContext) {
	list, err := server.Play.ListReleases(r.Context())
	if err != nil {
		server.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, release := range list {
		out = append(out, releaseJSON(release.ID, release.Round, release.Label, release.ChallengeIDs, release.ReleasedAt, release.ReleasedBy))
	}
	writeJSON(w, http.StatusOK, out)
}

func (server *Server) adminCreateRelease(w http.ResponseWriter, r *http.Request, current *adminContext) {
	var body struct {
		Round        int      `json:"round"`
		ChallengeIDs []string `json:"challengeIds"`
		Label        string   `json:"label"`
		Confirm      bool     `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !body.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirm_required", "Confirm the release first.", nil)
		return
	}
	release, created, err := server.Play.CreateRelease(r.Context(), current.Admin.ID, r.Header.Get("Idempotency-Key"), body.Round, body.ChallengeIDs, body.Label)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, releaseJSON(release.ID, release.Round, release.Label, release.ChallengeIDs, release.ReleasedAt, release.ReleasedBy))
}

// adminTakeBack closes released challenges again. Unlike a release it needs no idempotency key: closing twice changes nothing.
func (server *Server) adminTakeBack(w http.ResponseWriter, r *http.Request, current *adminContext) {
	var body struct {
		Round        int      `json:"round"`
		ChallengeIDs []string `json:"challengeIds"`
		Confirm      bool     `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !body.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirm_required", "Confirm taking the challenges back first.", nil)
		return
	}
	count, err := server.Play.TakeBack(r.Context(), current.Admin.ID, body.Round, body.ChallengeIDs)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"round": body.Round, "challengeIds": body.ChallengeIDs, "takenBack": count})
}

func (server *Server) adminRoundAction(w http.ResponseWriter, r *http.Request, current *adminContext) {
	round, err := strconv.Atoi(r.PathValue("round"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return
	}
	state, err := server.Play.RoundAction(r.Context(), current.Admin.ID, round, r.PathValue("action"))
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, roundsJSON([]playRound{*state})[0])
}

func releaseJSON(id string, round int, label string, ids []string, at time.Time, by string) map[string]any {
	body := map[string]any{"id": id, "round": round, "challengeIds": ids, "releasedAt": at, "releasedBy": by}
	if label != "" {
		body["label"] = label
	}

	return body
}

// ---------------------------------------------------------------- announcements, audit log, corrections

func announcementJSON(item play.Announcement) map[string]any {
	return map[string]any{"id": item.ID, "body": item.Body, "createdAt": item.CreatedAt}
}

func (server *Server) adminAnnouncements(w http.ResponseWriter, r *http.Request, _ *adminContext) {
	list, err := server.Play.ListAnnouncements(r.Context())
	if err != nil {
		server.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		out = append(out, announcementJSON(item))
	}
	writeJSON(w, http.StatusOK, out)
}

func (server *Server) adminCreateAnnouncement(w http.ResponseWriter, r *http.Request, current *adminContext) {
	var body struct {
		Body string `json:"body"`
	}
	if !decode(w, r, &body) {
		return
	}
	item, err := server.Play.CreateAnnouncement(r.Context(), current.Admin.ID, body.Body)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, announcementJSON(*item))
}

func (server *Server) adminAuditLog(w http.ResponseWriter, r *http.Request, _ *adminContext) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, err := server.Play.AuditLog(r.Context(), limit, before)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, entry := range list {
		detail := any(map[string]any{})
		if len(entry.Detail) > 0 {
			_ = json.Unmarshal(entry.Detail, &detail)
		}
		out = append(out, map[string]any{"id": entry.ID, "adminEmail": entry.AdminEmail, "action": entry.Action, "target": entry.Target, "detail": detail, "createdAt": entry.CreatedAt})
	}
	writeJSON(w, http.StatusOK, out)
}

func (server *Server) adminScoreCorrection(w http.ResponseWriter, r *http.Request, current *adminContext) {
	var body struct {
		TeamID string `json:"teamId"`
		Points int    `json:"points"`
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	entry, err := server.Play.AddCorrection(r.Context(), current.Admin.ID, body.TeamID, body.Points, body.Reason)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": entry.ID, "teamId": entry.TeamID, "kind": "correction", "points": entry.Points, "reason": entry.Reason, "createdAt": entry.CreatedAt})
}

// adminRegistration opens or closes team registration.
func (server *Server) adminRegistration(w http.ResponseWriter, r *http.Request, current *adminContext) {
	var body struct {
		Open bool `json:"open"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := server.Play.SetRegistrationOpen(r.Context(), current.Admin.ID, body.Open); err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": body.Open})
}

// adminEditTeam corrects a team's name, leader email and member details.
func (server *Server) adminEditTeam(w http.ResponseWriter, r *http.Request, current *adminContext) {
	var body struct {
		TeamName string       `json:"teamName"`
		Email    string       `json:"email"`
		Members  []memberJSON `json:"members"`
	}
	if !decode(w, r, &body) {
		return
	}
	edit := play.TeamEdit{Name: body.TeamName, LeaderEmail: body.Email}
	for _, member := range body.Members {
		edit.Members = append(edit.Members, play.Member{ID: member.ID, Name: member.Name, Email: member.Email, University: member.University, Year: member.Year, Phone: member.Phone})
	}
	team, err := server.Play.UpdateTeam(r.Context(), current.Admin.ID, r.PathValue("id"), edit)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, teamJSON{ID: team.ID, Name: team.Name, Status: team.Status})
}

// adminDeleteTeam removes a team that has not played.
func (server *Server) adminDeleteTeam(w http.ResponseWriter, r *http.Request, current *adminContext) {
	if err := server.Play.DeleteTeam(r.Context(), current.Admin.ID, r.PathValue("id")); err != nil {
		server.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
