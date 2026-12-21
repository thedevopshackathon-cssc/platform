package httpapi

import (
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/config"
)

var paramPattern = regexp.MustCompile(`\{[^}]+\}`)

// normalise turns /challenges/{challengeId}/open and /challenges/{id}/open into the same thing.
func normalise(method string, path string) string {
	return strings.ToUpper(method) + " " + paramPattern.ReplaceAllString(path, "{}")
}

// Every route the server serves must be in api/openapi.yaml, with the same method and path. This keeps the typed client in
// packages/api-client honest. Routes in the spec that are not built yet are listed below, and the list must stay accurate.
func TestRoutesMatchTheOpenAPIFile(t *testing.T) {
	data, err := os.ReadFile("../../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for path, operations := range spec.Paths {
		for method := range operations {
			if method == "get" || method == "post" || method == "put" || method == "patch" || method == "delete" {
				documented[normalise(method, path)] = true
			}
		}
	}

	server := New(nil, &config.Config{}, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	implemented := map[string]bool{}
	for _, pattern := range server.Routes() {
		method, path, _ := strings.Cut(pattern, " ")
		implemented[normalise(method, strings.TrimPrefix(path, apiPrefix))] = true
	}

	for route := range implemented {
		if !documented[route] {
			t.Errorf("%s is served but is not in api/openapi.yaml", route)
		}
	}

	// Documented but not built yet (Phase 4 and later). Remove a line when the route is built.
	notBuilt := map[string]bool{
		"GET /admin/review/attempts": true,
		"GET /admin/health":          true,
		"PUT /admin/rounds/{}/note":  true,
		"POST /sessions/{}/input":    true,
	}
	missing := []string{}
	for route := range documented {
		if !implemented[route] && !notBuilt[route] {
			missing = append(missing, route)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("documented in openapi.yaml but not served and not on the not-built list: %v", missing)
	}
	for route := range notBuilt {
		if implemented[route] {
			t.Errorf("%s is built now; remove it from the not-built list", route)
		}
	}
}

// Each host in infra/Caddyfile forwards only the paths it lists. A new route that is missing from the list works in the tests
// and then answers 404 in the real stack, so every route the server has must be reachable on the host that needs it.
func TestCaddyfileForwardsEveryRoute(t *testing.T) {
	data, err := os.ReadFile("../../../../infra/Caddyfile")
	if err != nil {
		t.Fatal(err)
	}
	lists := map[string][]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		for _, name := range []string{"@team", "@admin", "@public"} {
			if strings.HasPrefix(line, name+" path ") {
				lists[name] = append(lists[name], strings.Fields(strings.TrimPrefix(line, name+" path "))...)
			}
		}
	}
	covered := func(list []string, path string) bool {
		for _, pattern := range list {
			if pattern == path || strings.HasSuffix(pattern, "/*") && strings.HasPrefix(path, strings.TrimSuffix(pattern, "*")) {
				return true
			}
		}

		return false
	}

	server := New(nil, &config.Config{}, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	missing := []string{}
	for _, pattern := range server.Routes() {
		_, path, _ := strings.Cut(pattern, " ")
		// A route with a {name} in it is checked as an example path.
		example := paramPattern.ReplaceAllString(path, "x")
		switch {
		case strings.HasPrefix(path, apiPrefix+"/admin/") || path == apiPrefix+"/auth/logout":
			if !covered(lists["@admin"], example) {
				missing = append(missing, pattern+" (admin host)")
			}
		case strings.HasSuffix(path, "/leaderboard") || strings.HasSuffix(path, "/leaderboard/stream"):
			if !covered(lists["@team"], example) && !covered(lists["@public"], example) {
				missing = append(missing, pattern+" (portal or leaderboard host)")
			}
		case strings.HasPrefix(path, apiPrefix+"/admin"):
		default:
			if !covered(lists["@team"], example) {
				missing = append(missing, pattern+" (portal host)")
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("these routes are not forwarded by infra/Caddyfile:\n%s", strings.Join(missing, "\n"))
	}
}
