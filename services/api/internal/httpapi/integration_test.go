package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/config"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/events"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/play"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/sim"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/store"
)

const (
	challengeDir = "../../../../../challenges-private/linux"
	themeFile    = "../../../../themes/gotham/theme.yaml"
	eventFile    = "../../../../config/event.yaml"
	adminEmail   = "admin@example.test"
	adminSecret  = "correct horse battery staple"
	secret       = "0123456789abcdef0123456789abcdef-test-secret"
)

// relaxLimits lifts the per-address sign-in and registration limits for tests that create many teams.
var relaxLimits bool

// harness is one running api on its own database.
type harness struct {
	t           *testing.T
	url         string
	databaseURL string
	server      *httptest.Server
	service     *play.Service
	storage     *store.Store
}

// newDatabase creates an empty database for one test and removes it afterwards.
func newDatabase(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set (for example postgres://postgres:x@localhost:55432/postgres?sslmode=disable)")
	}
	if _, err := os.Stat(challengeDir); err != nil {
		t.Skip("challenges-private is not checked out next to platform")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := fmt.Sprintf("hk_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := pgx.Connect(ctx, base)
		if err == nil {
			_, _ = cleanup.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			cleanup.Close(ctx)
		}
	})

	return strings.Replace(base, "/postgres?", "/"+name+"?", 1)
}

// start builds an api (service, simulator, HTTP) on a database. Calling it again on the same database acts like a restart.
func start(t *testing.T, databaseURL string) *harness {
	t.Helper()
	ctx := context.Background()
	settings := &config.Config{
		ChallengeDir: challengeDir, ThemeFile: themeFile, EventFile: eventFile, SessionSecret: secret,
		AdminEmail: adminEmail, AdminPassword: adminSecret, DatabaseURL: databaseURL,
	}
	event, err := config.Load2ForTest(eventFile)
	if err != nil {
		t.Fatal(err)
	}
	// The real event needs 3 to 4 people per team; most tests only need a one-person team.
	event.TeamMinSize = 1
	settings.Event = event

	storage, err := store.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	simulator, err := sim.New(sim.Config{ChallengeDir: challengeDir, ThemeFile: themeFile})
	if err != nil {
		t.Fatal(err)
	}
	service := play.New(storage, simulator, auth.NewSessions(storage.Pool, secret), events.NewHub(), settings)
	if err := service.SyncCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	if err := service.EnsureAdmin(ctx); err != nil {
		t.Fatal(err)
	}
	// Registration starts closed; tests that are not about that open it.
	if _, err := storage.Pool.Exec(ctx, `UPDATE settings SET value = 'true' WHERE key = 'registration_open'`); err != nil {
		t.Fatal(err)
	}
	api := New(service, settings, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if relaxLimits {
		// Many test teams share one address, which the sign-in and registration limits are meant to slow down.
		api.loginByAddress = auth.NewLimiter(time.Millisecond, 100000)
		api.loginByEmail = auth.NewLimiter(time.Millisecond, 100000)
		api.registerLimit = auth.NewLimiter(time.Millisecond, 100000)
		api.verifyLimit = auth.NewLimiter(time.Millisecond, 100000)
		api.resendLimit = auth.NewLimiter(time.Millisecond, 100000)
	}
	server := httptest.NewServer(api.Handler())
	t.Cleanup(func() { server.Close(); storage.Close() })

	return &harness{t: t, url: server.URL, databaseURL: databaseURL, server: server, service: service, storage: storage}
}

// client is a browser: a cookie jar and the CSRF token from /me.
type client struct {
	h    *harness
	http *http.Client
	csrf string
}

func (h *harness) newClient() *client {
	jar, _ := cookiejar.New(nil)
	return &client{h: h, http: &http.Client{Jar: jar}}
}

// call sends JSON and returns the status and the decoded body.
func (c *client) call(method string, path string, body any, headers ...string) (int, map[string]any, []any) {
	c.h.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, c.h.url+apiPrefix+path, reader)
	if err != nil {
		c.h.t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.csrf != "" && method != http.MethodGet {
		request.Header.Set("X-CSRF-Token", c.csrf)
	}
	for index := 0; index+1 < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}
	response, err := c.http.Do(request)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	var object map[string]any
	var list []any
	if len(data) > 0 {
		if data[0] == '[' {
			_ = json.Unmarshal(data, &list)
		} else {
			_ = json.Unmarshal(data, &object)
		}
	}

	return response.StatusCode, object, list
}

func validTeam(name string, email string) map[string]any {
	return map[string]any{
		"teamName": name, "email": email, "password": "a long enough password", "consent": true,
		"members": []map[string]any{{"name": "Lead " + name, "email": email, "university": "SLIIT", "year": 2, "phone": "+94 77 123 4567"}},
	}
}

func expect(t *testing.T, got int, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status %d, want %d, body %v", got, want, body)
	}
}

// loginAdmin returns a logged in admin client.
func (h *harness) loginAdmin() *client {
	admin := h.newClient()
	status, body, _ := admin.call("POST", "/admin/auth/login", map[string]any{"email": adminEmail, "password": adminSecret})
	expect(h.t, status, 200, body)
	admin.csrf, _ = body["csrfToken"].(string)

	return admin
}

// approvedTeam registers a team, has the admin approve it, and logs it in.
func (h *harness) approvedTeam(admin *client, name string, email string) (*client, string) {
	h.t.Helper()
	team := h.newClient()
	status, body, _ := team.call("POST", "/auth/register", validTeam(name, email))
	expect(h.t, status, 201, body)
	id := body["id"].(string)
	status, body, _ = admin.call("POST", "/admin/teams/"+id+"/approve", map[string]any{})
	expect(h.t, status, 200, body)
	status, body, _ = team.call("POST", "/auth/login", map[string]any{"email": email, "password": "a long enough password"})
	expect(h.t, status, 200, body)
	team.csrf, _ = body["csrfToken"].(string)

	return team, id
}

// terminal is a WebSocket to a team's machine.
type terminal struct {
	t    *testing.T
	conn *websocket.Conn
	ctx  context.Context
}

func (c *client) openTerminal(sessionID string) *terminal {
	c.h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.h.t.Cleanup(cancel)
	address := strings.Replace(c.h.url, "http", "ws", 1) + apiPrefix + "/sessions/" + sessionID + "/stream"
	connection, _, err := websocket.Dial(ctx, address, &websocket.DialOptions{HTTPClient: c.http})
	if err != nil {
		c.h.t.Fatal(err)
	}
	c.h.t.Cleanup(func() { connection.CloseNow() })
	session := &terminal{t: c.h.t, conn: connection, ctx: ctx}
	session.read("$ ")

	return session
}

// read waits until the output ends with the wanted text and returns everything received.
func (term *terminal) read(until string) string {
	term.t.Helper()
	out := strings.Builder{}
	for {
		readCtx, cancel := context.WithTimeout(term.ctx, 10*time.Second)
		_, data, err := term.conn.Read(readCtx)
		cancel()
		if err != nil {
			term.t.Fatalf("terminal read: %v (so far %q)", err, out.String())
		}
		out.Write(data)
		if strings.HasSuffix(out.String(), until) {
			return out.String()
		}
	}
}

// run types a command and returns its output without the echo and the next prompt.
func (term *terminal) run(command string) string {
	term.t.Helper()
	if err := term.conn.Write(term.ctx, websocket.MessageBinary, []byte(command+"\r")); err != nil {
		term.t.Fatal(err)
	}
	out := term.read("$ ")
	out = strings.ReplaceAll(out, "\r\n", "\n")
	out = strings.TrimPrefix(out, command+"\n")
	if index := strings.LastIndex(out, "learner@"); index >= 0 {
		out = out[:index]
	}

	// The prompt is coloured, so the colour code that opens it is left at the end of the output.
	out = trailingColour.ReplaceAllString(out, "")

	return strings.TrimSpace(out)
}

// sendKeys types raw keystrokes and waits until the screen contains the wanted text.
func (term *terminal) sendKeys(keys string, wanted string) string {
	term.t.Helper()
	if err := term.conn.Write(term.ctx, websocket.MessageBinary, []byte(keys)); err != nil {
		term.t.Fatal(err)
	}
	out := strings.Builder{}
	for {
		readCtx, cancel := context.WithTimeout(term.ctx, 10*time.Second)
		_, data, err := term.conn.Read(readCtx)
		cancel()
		if err != nil {
			term.t.Fatalf("terminal read: %v (so far %q)", err, out.String())
		}
		out.Write(data)
		if strings.Contains(out.String(), wanted) {
			return out.String()
		}
	}
}

var _ = bufio.NewReader
var _ = regexp.MustCompile

var trailingColour = regexp.MustCompile(`(?:\x1b\[[0-9;]*m)+$`)

var regexp5 = regexp.MustCompile(`called (\S+) joins the`)

func optionsOf(step any) []string {
	out := []string{}
	if items, ok := step.(map[string]any)["options"].([]any); ok {
		for _, item := range items {
			out = append(out, item.(string))
		}
	}

	return out
}

// dialExpectFailure tries a WebSocket and returns the HTTP status of a refusal.
func dialExpectFailure(c *client, address string) (*websocket.Conn, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connection, response, err := websocket.Dial(ctx, address, &websocket.DialOptions{HTTPClient: c.http})
	status := 0
	if response != nil {
		status = response.StatusCode
	}

	return connection, status, err
}
