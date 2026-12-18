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
			if method == "get" || method == "post" || method == "put" || method == "delete" {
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
		"POST /admin/announcements":     true,
		"GET /announcements":            true,
		"POST /admin/score-corrections": true,
		"GET /admin/review/attempts":    true,
		"GET /admin/audit-log":          true,
		"GET /admin/health":             true,
		"PUT /admin/rounds/{}/note":     true,
		"POST /sessions/{}/input":       true,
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
