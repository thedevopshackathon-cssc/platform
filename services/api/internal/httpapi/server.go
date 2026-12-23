// Package httpapi serves the REST API, server-sent events and the terminal WebSocket.
package httpapi

import (
	"encoding/hex"
	"sync"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/config"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
)

// Cookie names for the two kinds of login.
const (
	teamCookie  = "hk_team"
	adminCookie = "hk_admin"
	apiPrefix   = "/api/v1"
)

// Server is the HTTP face of the service.
type Server struct {
	Play   *play.Service
	Config *config.Config
	Logger *slog.Logger

	routes         []string
	loginByAddress *auth.Limiter
	loginByEmail   *auth.Limiter
	registerLimit  *auth.Limiter
	verifyLimit    *auth.Limiter
	resendLimit    *auth.Limiter
	wsLimit        *auth.Limiter

	// The leaderboard is built once a second for every viewer; live streams are counted and capped.
	boardMu     sync.Mutex
	boardBody   map[string]any
	boardAt     time.Time
	boardVersion uint64
	streamMu    sync.Mutex
	streamTotal int
	streamsBy   map[string]int
}

// New builds the server.
func New(service *play.Service, config *config.Config, logger *slog.Logger) *Server {
	return &Server{
		Play: service, Config: config, Logger: logger,
		// Many students sit behind one campus address, so the per-address limits are generous and the real protection is per
		// account: loginByEmail is keyed by address plus email, so a stranger cannot use up someone else's attempts.
		loginByAddress: auth.NewLimiter(time.Second, 60),
		loginByEmail:   auth.NewLimiter(6*time.Second, 5),
		registerLimit:  auth.NewLimiter(5*time.Second, 10),
		verifyLimit:    auth.NewLimiter(time.Second, 30),
		resendLimit:    auth.NewLimiter(10*time.Second, 10),
		wsLimit:        auth.NewLimiter(10*time.Millisecond, 8000),
		streamsBy:      map[string]int{},
	}
}

// Handler returns the whole API as one http.Handler.
func (server *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, handler http.HandlerFunc) {
		server.routes = append(server.routes, pattern)
		mux.HandleFunc(pattern, handler)
	}

	handle("GET "+apiPrefix+"/healthz", server.healthz)
	handle("GET "+apiPrefix+"/event", server.publicEvent)
	handle("GET "+apiPrefix+"/leaderboard", server.leaderboard)
	handle("GET "+apiPrefix+"/leaderboard/stream", server.leaderboardStream)

	handle("POST "+apiPrefix+"/auth/register", server.register)
	handle("POST "+apiPrefix+"/auth/verify-email", server.verifyEmail)
	handle("POST "+apiPrefix+"/auth/resend-code", server.resendCode)
	handle("POST "+apiPrefix+"/auth/forgot-password", server.forgotPassword)
	handle("POST "+apiPrefix+"/auth/reset-password", server.resetPassword)
	handle("POST "+apiPrefix+"/auth/login", server.login)
	handle("POST "+apiPrefix+"/auth/logout", server.logout)
	handle("POST "+apiPrefix+"/auth/change-password", server.team(server.changePassword))

	handle("GET "+apiPrefix+"/me", server.team(server.me))
	handle("GET "+apiPrefix+"/events", server.team(server.teamEvents))
	handle("GET "+apiPrefix+"/announcements", server.team(server.announcements))
	handle("GET "+apiPrefix+"/challenges", server.team(server.listChallenges))
	handle("GET "+apiPrefix+"/challenges/{id}", server.team(server.getChallenge))
	handle("POST "+apiPrefix+"/challenges/{id}/open", server.team(server.openChallenge))
	handle("POST "+apiPrefix+"/challenges/{id}/lock", server.team(server.lockChallenge))
	handle("POST "+apiPrefix+"/challenges/{id}/lock/release", server.team(server.releaseChallengeLock))
	handle("POST "+apiPrefix+"/challenges/{id}/reset", server.team(server.resetMachine))
	handle("POST "+apiPrefix+"/challenges/{id}/steps/{step}/verify", server.team(server.verifyStep))
	handle("POST "+apiPrefix+"/challenges/{id}/steps/{step}/hint", server.team(server.notYet))
	handle("POST "+apiPrefix+"/challenges/{id}/steps/{step}/skip", server.team(server.skipStep))
	handle("GET "+apiPrefix+"/sessions/{id}/stream", server.terminalStream)

	handle("POST "+apiPrefix+"/admin/auth/login", server.adminLogin)
	handle("GET "+apiPrefix+"/admin/me", server.admin(server.adminMe))
	handle("GET "+apiPrefix+"/admin/teams", server.admin(server.adminTeams))
	handle("POST "+apiPrefix+"/admin/registration", server.admin(server.adminRegistration))
	handle("PATCH "+apiPrefix+"/admin/teams/{id}", server.admin(server.adminEditTeam))
	handle("DELETE "+apiPrefix+"/admin/teams/{id}", server.admin(server.adminDeleteTeam))
	handle("POST "+apiPrefix+"/admin/teams/{id}/{action}", server.admin(server.adminTeamAction))
	handle("GET "+apiPrefix+"/admin/challenges", server.admin(server.adminChallenges))
	handle("GET "+apiPrefix+"/admin/releases", server.admin(server.adminReleases))
	handle("POST "+apiPrefix+"/admin/releases", server.admin(server.adminCreateRelease))
	handle("POST "+apiPrefix+"/admin/releases/take-back", server.admin(server.adminTakeBack))
	handle("GET "+apiPrefix+"/admin/announcements", server.admin(server.adminAnnouncements))
	handle("POST "+apiPrefix+"/admin/announcements", server.admin(server.adminCreateAnnouncement))
	handle("GET "+apiPrefix+"/admin/audit-log", server.admin(server.adminAuditLog))
	handle("POST "+apiPrefix+"/admin/score-corrections", server.admin(server.adminScoreCorrection))
	handle("POST "+apiPrefix+"/admin/rounds/{round}/{action}", server.admin(server.adminRoundAction))

	return server.recoverer(server.securityHeaders(mux))
}

// ---------------------------------------------------------------- responses

type problem struct {
	Code   string            `json:"code"`
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Detail string            `json:"detail,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

func writeProblem(w http.ResponseWriter, status int, code string, title string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{Code: code, Title: title, Status: status, Fields: fields})
}

// fail turns a service error into the right response. Unknown errors are logged and shown as a plain 500.
func (server *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var fields play.FieldErrors
	switch {
	case errors.As(err, &fields):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_input", "Some fields need fixing.", fields)
	case errors.Is(err, play.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, play.ErrRoundNotRunning):
		writeProblem(w, http.StatusConflict, "round_not_running", "The round is not running right now.", nil)
	case errors.Is(err, play.ErrStepSkipped):
		writeProblem(w, http.StatusConflict, "step_skipped", "You skipped this question, so it can no longer be answered.", nil)
	case errors.Is(err, play.ErrConflict):
		writeProblem(w, http.StatusConflict, "conflict", "That is not possible in the current state.", nil)
	case errors.Is(err, play.ErrRateLimited):
		w.Header().Set("Retry-After", "2")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Wait a moment.", nil)
	case errors.Is(err, play.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "Not allowed.", nil)
	case errors.Is(err, play.ErrInvalid):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_input", "That request is not valid.", nil)
	case errors.Is(err, play.ErrNotDriver):
		writeProblem(w, http.StatusLocked, "challenge_busy", "A teammate is working on this question.", nil)
	case errors.Is(err, auth.ErrBusy):
		w.Header().Set("Retry-After", "5")
		writeProblem(w, http.StatusServiceUnavailable, "busy", "Many people are logging in right now. Try again in a few seconds.", nil)
	case errors.Is(err, context.Canceled):
		return
	default:
		server.Logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal", "Something went wrong on our side.", nil)
	}
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		writeProblem(w, http.StatusBadRequest, "bad_request", "The request body is not valid JSON.", nil)
		return false
	}

	return true
}

// ---------------------------------------------------------------- middleware

func (server *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				server.Logger.Error("panic in handler", "path", r.URL.Path, "panic", recovered)
				writeProblem(w, http.StatusInternalServerError, "internal", "Something went wrong on our side.", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (server *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// clientAddress is the caller's address for rate limits. Behind a trusted proxy it is the last X-Forwarded-For entry, the one the
// proxy itself added, so a header the caller sent cannot choose its own address. An IPv6 address stands for its whole /64,
// because one home or phone connection owns billions of addresses in that block.
func (server *Server) clientAddress(r *http.Request) string {
	host := ""
	if server.Config.TrustProxy {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			host = strings.TrimSpace(parts[len(parts)-1])
		}
	}
	if host == "" {
		var err error
		host, _, err = net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}

	return host
}

// sameOrigin allows a request whose Origin is this host or a configured origin. Requests with no Origin header are fine.
func (server *Server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if parsed.Host == r.Host {
		return true
	}
	for _, allowed := range server.Config.AllowedOrigins {
		if allowed == origin {
			return true
		}
	}

	return false
}

type teamContext struct {
	Team    *play.Team
	Session *auth.Session
}

// team wraps a handler that needs a logged in, approved team. State changing requests must also carry the CSRF token.
func (server *Server) team(handler func(http.ResponseWriter, *http.Request, *teamContext)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		if !server.checkWrite(w, r, session) {
			return
		}
		// Every action on a question knows which login session it comes from, so only the driver can act.
		r = r.WithContext(play.WithHolder(r.Context(), holderOf(session)))
		handler(w, r, &teamContext{Team: team, Session: session})
	}
}

// holderOf names a login session for the question lock. It is a hash of the cookie, never the cookie itself.
func holderOf(session *auth.Session) string {
	return hex.EncodeToString(session.TokenHash)
}

// checkWrite enforces the Origin and CSRF rules on requests that change something.
func (server *Server) checkWrite(w http.ResponseWriter, r *http.Request, session *auth.Session) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	if !server.sameOrigin(r) || !server.Play.Sessions.CheckCSRF(session, r.Header.Get("X-CSRF-Token")) {
		writeProblem(w, http.StatusForbidden, "csrf", "The request was refused. Reload the page and try again.", nil)
		return false
	}

	return true
}

type adminContext struct {
	Admin   *play.Admin
	Session *auth.Session
}

func (server *Server) admin(handler func(http.ResponseWriter, *http.Request, *adminContext)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(adminCookie)
		if err != nil {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "Please log in.", nil)
			return
		}
		session, err := server.Play.Sessions.Lookup(r.Context(), auth.KindAdmin, cookie.Value)
		if err != nil {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "Please log in.", nil)
			return
		}
		admin, err := server.Play.AdminByID(r.Context(), session.AdminID)
		if err != nil {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "Please log in.", nil)
			return
		}
		if !server.checkWrite(w, r, session) {
			return
		}
		handler(w, r, &adminContext{Admin: admin, Session: session})
	}
}

func (server *Server) setCookie(w http.ResponseWriter, name string, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", Expires: expires, HttpOnly: true,
		Secure: server.Config.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
}

func (server *Server) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: server.Config.CookieSecure, SameSite: http.SameSiteLaxMode})
}

func (server *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := server.Play.Store.Pool.Ping(ctx); err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "unhealthy", "The database is not reachable.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (server *Server) notYet(w http.ResponseWriter, r *http.Request, _ *teamContext) {
	writeProblem(w, http.StatusNotImplemented, "not_implemented", "This arrives in a later phase.", nil)
}

// Routes lists every route the server registers, as "METHOD /path", so a test can compare them with api/openapi.yaml.
func (server *Server) Routes() []string {
	server.Handler()

	return append([]string(nil), server.routes...)
}
