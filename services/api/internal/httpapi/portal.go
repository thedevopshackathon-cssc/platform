package httpapi

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/events"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
)

func (server *Server) publicEvent(w http.ResponseWriter, r *http.Request) {
	states, err := server.Play.RoundStates(r.Context())
	if err != nil {
		server.fail(w, r, err)
		return
	}
	registrationOpen, err := server.Play.RegistrationOpen(r.Context())
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": server.Config.Event.Name, "edition": server.Config.Event.Edition,
		"rounds": roundsJSON(states), "serverTime": time.Now().UTC(),
		"registration": map[string]any{"open": registrationOpen, "teamMinSize": max(server.Config.Event.TeamMinSize, 1), "teamMaxSize": server.Config.Event.TeamMaxSize},
	})
}

func roundsJSON(states []play.RoundState) []map[string]any {
	out := make([]map[string]any, 0, len(states))
	for _, state := range states {
		out = append(out, map[string]any{"round": state.Round, "status": state.Status, "startedAt": state.StartedAt, "endedAt": state.EndedAt, "frozen": state.Frozen, "nextReleaseNote": state.NextNote, "plannedStartAt": state.PlannedStart, "challengeCount": state.ChallengeCount, "preparing": state.Preparing})
	}

	return out
}

func summaryJSON(item play.ChallengeSummary) map[string]any {
	return map[string]any{
		"id": item.ID, "title": item.Title, "cardName": item.CardName, "track": item.Track, "difficulty": item.Difficulty, "points": item.Points,
		"stepCount": item.StepCount, "stepsPassed": item.StepsPassed, "pointsEarned": item.Earned, "releasedAt": item.ReleasedAt,
	}
}

func (server *Server) listChallenges(w http.ResponseWriter, r *http.Request, current *teamContext) {
	list, err := server.Play.ListChallenges(r.Context(), current.Team.ID)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	track, difficulty, query := r.URL.Query().Get("track"), r.URL.Query().Get("difficulty"), r.URL.Query().Get("q")
	out := []map[string]any{}
	for _, item := range list {
		if (track != "" && item.Track != track) || (difficulty != "" && item.Difficulty != difficulty) {
			continue
		}
		if query != "" && !containsFold(item.Title, query) && !containsFold(item.CardName, query) {
			continue
		}
		summary := summaryJSON(item)
		// A teammate is working on it right now.
		summary["inUse"] = server.Play.DriverBusy(current.Team.ID, item.ID, holderOf(current.Session))
		out = append(out, summary)
	}
	writeJSON(w, http.StatusOK, out)
}

// lockChallenge is a page asking for a question: the driver's page reports in every 20 seconds, and a teammate's page asks until
// the question is free, or takes it over once the driver has gone quiet.
func (server *Server) lockChallenge(w http.ResponseWriter, r *http.Request, current *teamContext) {
	var body struct {
		TakeOver bool `json:"takeOver"`
	}
	if r.ContentLength != 0 && !decode(w, r, &body) {
		return
	}
	state, err := server.Play.LockStatus(r.Context(), current.Team.ID, r.PathValue("id"), holderOf(current.Session), body.TakeOver)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"driver": state.Driver, "canTakeOver": state.CanTakeOver, "secondsLeft": state.SecondsLeft})
}

// releaseChallengeLock gives a question up when its driver leaves the page.
func (server *Server) releaseChallengeLock(w http.ResponseWriter, r *http.Request, current *teamContext) {
	server.Play.ReleaseDriver(current.Team.ID, r.PathValue("id"), holderOf(current.Session))
	w.WriteHeader(http.StatusNoContent)
}

func (server *Server) getChallenge(w http.ResponseWriter, r *http.Request, current *teamContext) {
	detail, err := server.Play.GetChallenge(r.Context(), current.Team.ID, r.PathValue("id"))
	if err != nil {
		server.fail(w, r, err)
		return
	}
	body := summaryJSON(detail.ChallengeSummary)
	body["story"] = detail.Story
	body["hasTerminal"] = detail.HasTerminal
	steps := make([]map[string]any, 0, len(detail.Steps))
	for _, step := range detail.Steps {
		item := map[string]any{"n": step.N, "kind": step.Kind, "prompt": step.Prompt, "weight": step.Weight, "state": step.State, "hintAvailable": step.HintAvailable, "hintUsed": false, "skippable": step.Skippable}
		if len(step.Options) > 0 {
			item["options"] = step.Options
		}
		steps = append(steps, item)
	}
	body["steps"] = steps
	writeJSON(w, http.StatusOK, body)
}

func (server *Server) openChallenge(w http.ResponseWriter, r *http.Request, current *teamContext) {
	result, err := server.Play.Open(r.Context(), current.Team.ID, r.PathValue("id"))
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId":     result.SessionID,
		"streamUrl":     apiPrefix + "/sessions/" + result.SessionID + "/stream",
		"initialOutput": base64.StdEncoding.EncodeToString(result.Initial),
	})
}

func (server *Server) verifyStep(w http.ResponseWriter, r *http.Request, current *teamContext) {
	step, err := strconv.Atoi(r.PathValue("step"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return
	}
	var body struct {
		Answer *string `json:"answer"`
	}
	if r.ContentLength != 0 && !decode(w, r, &body) {
		return
	}
	outcome, err := server.Play.Verify(r.Context(), current.Team.ID, r.PathValue("id"), step, body.Answer)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"passed": outcome.Passed, "message": outcome.Message, "challengeComplete": outcome.ChallengeComplete, "totalPoints": outcome.TotalPoints,
		"step": map[string]any{"n": outcome.Step.N, "state": outcome.Step.State, "pointsAwarded": outcome.Step.PointsAwarded},
	})
}

// resetMachine throws the team's machine away so the next open builds a fresh one. Points and finished questions stay.
func (server *Server) resetMachine(w http.ResponseWriter, r *http.Request, current *teamContext) {
	if err := server.Play.ResetMachine(r.Context(), current.Team.ID, r.PathValue("id")); err != nil {
		server.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// skipStep gives up on one step. It forfeits that step's points.
func (server *Server) skipStep(w http.ResponseWriter, r *http.Request, current *teamContext) {
	step, err := strconv.Atoi(r.PathValue("step"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.", nil)
		return
	}
	state, err := server.Play.Skip(r.Context(), current.Team.ID, r.PathValue("id"), step)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"n": state.N, "state": state.State, "pointsAwarded": 0})
}

// announcements lists the messages from the organisers, newest first.
func (server *Server) announcements(w http.ResponseWriter, r *http.Request, _ *teamContext) {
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

// ---------------------------------------------------------------- leaderboard

// leaderboardJSON returns the standings, rebuilt at most once a second (and at once after a change) however many viewers ask, so a crowd of spectators
// cannot use up the database connections that players need.
func (server *Server) leaderboardJSON(r *http.Request) (map[string]any, error) {
	server.boardMu.Lock()
	defer server.boardMu.Unlock()
	// The copy is reused only while nothing changed on the leaderboard topic and it is under a second old.
	version := server.Play.Hub.Version("leaderboard")
	if server.boardBody != nil && version == server.boardVersion && time.Since(server.boardAt) < time.Second {
		return server.boardBody, nil
	}
	body, err := server.buildLeaderboard(r)
	if err != nil {
		return nil, err
	}
	server.boardBody, server.boardAt, server.boardVersion = body, time.Now(), version

	return body, nil
}

func (server *Server) buildLeaderboard(r *http.Request) (map[string]any, error) {
	rows, err := server.Play.Leaderboard(r.Context())
	if err != nil {
		return nil, err
	}
	states, err := server.Play.RoundStates(r.Context())
	if err != nil {
		return nil, err
	}
	frozen := false
	for _, state := range states {
		if state.Round == 1 {
			frozen = state.Frozen
		}
	}
	list := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		list = append(list, map[string]any{"rank": row.Rank, "teamName": row.TeamName, "points": row.Points, "reachedAt": row.ReachedAt, "solved": row.Solved, "university": row.University})
	}

	return map[string]any{"round": 1, "frozen": frozen, "generatedAt": time.Now().UTC(), "rows": list}, nil
}

func (server *Server) leaderboard(w http.ResponseWriter, r *http.Request) {
	body, err := server.leaderboardJSON(r)
	if err != nil {
		server.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=1")
	writeJSON(w, http.StatusOK, body)
}

// stream sends server-sent events: a snapshot first, then one every time something changes (at most one a second).
func (server *Server) stream(w http.ResponseWriter, r *http.Request, topics []string, snapshot func() (string, any, error)) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeProblem(w, http.StatusInternalServerError, "internal", "Streaming is not supported here.", nil)
		return
	}
	// Each open stream holds a connection; cap them in total and per address (many students share one campus address).
	address := server.clientAddress(r)
	if !server.openStream(address) {
		w.Header().Set("Retry-After", "10")
		writeProblem(w, http.StatusServiceUnavailable, "too_many_streams", "Too many live connections right now. Reload in a moment.", nil)
		return
	}
	defer server.closeStream(address)
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	merged := make(chan events.Event, 32)
	for _, topic := range topics {
		channel, stop := server.Play.Hub.Subscribe(topic)
		defer stop()
		go func() {
			for {
				select {
				case event, open := <-channel:
					if !open {
						return
					}
					select {
					case merged <- event:
					default:
					}
				case <-r.Context().Done():
					return
				}
			}
		}()
	}

	send := func(name string, data any) bool {
		body, err := jsonString(data)
		if err != nil {
			return false
		}
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, body)
		flusher.Flush()

		return err == nil
	}
	if name, data, err := snapshot(); err == nil {
		send(name, data)
	}

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	var last time.Time
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			_, _ = fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		case event := <-merged:
			// Coalesce bursts: wait out the rest of the second, then send the latest state once.
			if wait := time.Second - time.Since(last); wait > 0 {
				time.Sleep(wait)
				drain(merged)
			}
			last = time.Now()
			if name, data, err := snapshot(); err == nil {
				if event.Name != "changed" {
					send(event.Name, event.Data)
				}
				send(name, data)
			}
		}
	}
}

func drain(channel chan events.Event) {
	for {
		select {
		case <-channel:
		default:
			return
		}
	}
}

func (server *Server) leaderboardStream(w http.ResponseWriter, r *http.Request) {
	server.stream(w, r, []string{"leaderboard"}, func() (string, any, error) {
		body, err := server.leaderboardJSON(r)
		return "leaderboard", body, err
	})
}

func (server *Server) teamEvents(w http.ResponseWriter, r *http.Request, current *teamContext) {
	server.stream(w, r, []string{"all", "team:" + current.Team.ID}, func() (string, any, error) {
		standing, err := server.Play.StandingOf(r.Context(), current.Team.ID)
		return "score", map[string]any{"totalPoints": standing.Points, "rank": standing.Rank}, err
	})
}

// Limits on live (server-sent event) connections.
const (
	maxStreams           = 1500
	maxStreamsPerAddress = 150
)

func (server *Server) openStream(address string) bool {
	server.streamMu.Lock()
	defer server.streamMu.Unlock()
	if server.streamTotal >= maxStreams || server.streamsBy[address] >= maxStreamsPerAddress {
		return false
	}
	server.streamTotal++
	server.streamsBy[address]++

	return true
}

func (server *Server) closeStream(address string) {
	server.streamMu.Lock()
	defer server.streamMu.Unlock()
	server.streamTotal--
	if server.streamsBy[address] <= 1 {
		delete(server.streamsBy, address)
	} else {
		server.streamsBy[address]--
	}
}
