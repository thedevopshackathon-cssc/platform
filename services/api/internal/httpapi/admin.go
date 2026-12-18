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
	if action == "reset-password" || action == "reset-progress" {
		writeProblem(w, http.StatusNotImplemented, "not_implemented", "This arrives in a later phase.", nil)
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
