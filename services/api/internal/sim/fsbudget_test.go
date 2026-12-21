package sim

import (
	"errors"
	"strings"
	"testing"
)

// A machine cannot be made to hold more than its memory budget, however the writes are repeated.
func TestMachineMemoryBudget(t *testing.T) {
	fs := &FS{nodes: map[string]*Node{}}
	chunk := strings.Repeat("x", 1<<20)

	var err error
	written := 0
	for written < 64 && err == nil {
		err = fs.Put("/tmp/file"+string(rune('a'+written%26))+string(rune('a'+written/26)), &Node{Content: chunk})
		written++
	}
	if !errors.Is(err, ErrNoSpace) {
		t.Fatalf("expected the memory budget to stop the writes, got %v after %d MiB", err, written)
	}
	if written > maxMachineBytes>>20+1 {
		t.Fatalf("the budget let %d MiB through", written)
	}
}
