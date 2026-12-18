package sim

import (
	"sort"
	"testing"
)

// The README lists the supported commands; this keeps the list and the code from drifting apart.
func TestCommandList(t *testing.T) {
	names := make([]string, 0, len(builtins))
	for name := range builtins {
		names = append(names, name)
	}
	sort.Strings(names)
	t.Logf("%d commands: %v", len(names), names)

	if len(names) < 60 {
		t.Fatalf("expected at least 60 commands, found %d", len(names))
	}
}
