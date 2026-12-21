package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
)

// terminalStream upgrades to a WebSocket and connects the browser terminal to the team's machine. Binary frames carry
// keystrokes in and screen output out. The team must own the session.
func (server *Server) terminalStream(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(teamCookie)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "Please log in.", nil)
		return
	}
	session, err := server.Play.Sessions.Lookup(r.Context(), auth.KindTeam, cookie.Value)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "Please log in.", nil)
		return
	}
	team, err := server.Play.TeamByID(r.Context(), session.TeamID)
	if err != nil || team.Status != "approved" {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "Please log in.", nil)
		return
	}
	attachment, err := server.Play.Attach(play.WithHolder(r.Context(), holderOf(session)), team.ID, r.PathValue("id"))
	if err != nil {
		server.fail(w, r, err)
		return
	}

	// Origin is checked by the library against the Host header, plus any configured origins.
	patterns := []string{}
	for _, origin := range server.Config.AllowedOrigins {
		if parsed := hostOf(origin); parsed != "" {
			patterns = append(patterns, parsed)
		}
	}
	connection, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: patterns})
	if err != nil {
		return
	}
	defer connection.CloseNow()
	connection.SetReadLimit(16 * 1024)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Keep idle connections alive through proxies, and notice dead ones.
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pingCtx, stop := context.WithTimeout(ctx, 10*time.Second)
				err := connection.Ping(pingCtx)
				stop()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	write := func(data []byte) error {
		for len(data) > 0 {
			chunk := data
			if len(chunk) > 32*1024 {
				chunk = data[:32*1024]
			}
			if err := connection.Write(ctx, websocket.MessageBinary, chunk); err != nil {
				return err
			}
			data = data[len(chunk):]
		}

		return nil
	}

	// Show the current screen: the prompt, or nano if the machine is still inside it.
	if err := write(attachment.Line.Reattach()); err != nil {
		return
	}
	limiter := server.wsLimit
	for {
		kind, message, err := connection.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == -1 && !errors.Is(err, context.Canceled) {
				server.Logger.Debug("terminal read ended", "error", err)
			}

			return
		}
		if kind == websocket.MessageText {
			continue // resize messages: the screen size is fixed for now
		}
		if !limiter.Allow("ws:" + session.TeamID + ":" + r.PathValue("id")) {
			_ = write([]byte("\r\n[too much input too fast]\r\n"))
			continue
		}
		// One message could otherwise carry thousands of commands, each one a database write. Typing, and even a pasted
		// snippet, is a few lines at most.
		if bytes.Count(message, []byte{'\n'})+bytes.Count(message, []byte{'\r'}) > maxLinesPerMessage {
			_ = write([]byte("\r\n[too many lines at once, send fewer]\r\n"))
			continue
		}
		// Stop playing the moment a round is paused or ended, without dropping the connection.
		out, err := attachment.Handle(ctx, message)
		if errors.Is(err, play.ErrRoundNotRunning) {
			_ = write([]byte("\r\n[the round is not running]\r\n"))
			continue
		}
		if errors.Is(err, play.ErrNotDriver) {
			_ = write([]byte("\r\n[a teammate is working on this question]\r\n"))
			continue
		}
		if err != nil {
			server.Logger.Error("terminal input failed", "error", err)
			_ = connection.Close(websocket.StatusInternalError, "terminal error")
			return
		}
		if err := write(out); err != nil {
			return
		}
	}
}

// maxLinesPerMessage is how many line breaks one terminal message may carry.
const maxLinesPerMessage = 20

func hostOf(origin string) string {
	for _, prefix := range []string{"https://", "http://"} {
		if len(origin) > len(prefix) && origin[:len(prefix)] == prefix {
			return origin[len(prefix):]
		}
	}

	return ""
}
