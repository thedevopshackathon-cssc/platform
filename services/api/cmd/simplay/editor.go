package main

import (
	"context"
	"fmt"
	"os"

	"golang.org/x/term"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/sim"
)

// runEditor passes raw keystrokes to the simulator's nano until it closes. It needs a real terminal.
func runEditor(ctx context.Context, simulator *sim.Sim, sessionID string) {
	descriptor := int(os.Stdin.Fd())

	if !term.IsTerminal(descriptor) {
		// Piped input cannot drive a full screen editor, so close it again.
		out, _ := simulator.Input(ctx, sessionID, []byte("\x18"))
		fmt.Print("\n(nano needs a real terminal; closed it again)\n" + string(out))
		return
	}

	state, err := term.MakeRaw(descriptor)
	if err != nil {
		fmt.Println("cannot switch the terminal to raw mode:", err)
		out, _ := simulator.Input(ctx, sessionID, []byte("\x18n"))
		fmt.Print(string(out))
		return
	}
	defer func() { _ = term.Restore(descriptor, state) }()
	enableVT()

	buffer := make([]byte, 256)
	for simulator.InEditor(sessionID) {
		count, err := os.Stdin.Read(buffer)
		if err != nil || count == 0 {
			return
		}
		out, _ := simulator.Input(ctx, sessionID, buffer[:count])
		_, _ = os.Stdout.Write(out)
	}
}
