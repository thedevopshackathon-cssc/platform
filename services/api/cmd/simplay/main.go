// Command simplay lets a person play one simulated challenge in a terminal. Spike tool, not shipped.
//
//	go run ./cmd/simplay -seed 7
//
// Type shell commands; nano opens full screen in a real terminal. Meta commands: :steps  :verify N [answer]  :hint N  :score  :quit
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/sim"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/terminal"
)

func main() {
	challengeDir := flag.String("challenges", "../../../challenges-private/linux", "folder with challenge files")
	themeFile := flag.String("theme", "../../themes/gotham/theme.yaml", "theme pack file for vocab")
	challengeID := flag.String("challenge", "night-shift-onboarding", "challenge id")
	seed := flag.Int64("seed", 1, "team seed: different seeds give different machines")
	flag.Parse()

	simulator, err := sim.New(sim.Config{ChallengeDir: *challengeDir, ThemeFile: *themeFile})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	ctx := context.Background()
	session, err := simulator.Start(ctx, terminal.StartRequest{TeamID: "player", ChallengeID: *challengeID, Seed: *seed, PackVersion: 1})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	title, story, _ := simulator.Story(session.ID)
	fmt.Printf("\n== %s ==\n%s\n\n", title, story)
	printSteps(simulator, session.ID)
	fmt.Print("\n" + string(session.Prompt))

	reader := bufio.NewScanner(os.Stdin)
	for reader.Scan() {
		line := strings.TrimSpace(reader.Text())

		switch {
		case line == ":quit":
			return
		case line == ":steps":
			printSteps(simulator, session.ID)
			fmt.Print(string(session.Prompt))
		case line == ":score":
			_, points, _ := simulator.Steps(session.ID)
			fmt.Printf("score: %d\n%s", points, session.Prompt)
		case strings.HasPrefix(line, ":hint "):
			number, _ := strconv.Atoi(strings.TrimPrefix(line, ":hint "))
			steps, _, _ := simulator.Steps(session.ID)
			for _, step := range steps {
				if step.N == number {
					fmt.Println("hint (costs points in the real game):", step.Hint)
				}
			}
			fmt.Print(string(session.Prompt))
		case strings.HasPrefix(line, ":verify "):
			fields := strings.SplitN(strings.TrimPrefix(line, ":verify "), " ", 2)
			number, _ := strconv.Atoi(fields[0])
			var answer *string
			if len(fields) == 2 {
				answer = &fields[1]
			}
			result, err := simulator.Verify(ctx, session.ID, number, answer)
			switch {
			case err != nil:
				fmt.Println("error:", err)
			case result.Passed:
				fmt.Println("PASS:", result.Message)
			default:
				fmt.Println("FAIL:", result.Message)
			}
			fmt.Print(string(session.Prompt))
		default:
			out, _ := simulator.Input(ctx, session.ID, []byte(line+"\n"))
			fmt.Print(string(out))
			if simulator.InEditor(session.ID) {
				runEditor(ctx, simulator, session.ID)
			}
		}
	}
}

func printSteps(simulator *sim.Sim, sessionID string) {
	steps, points, _ := simulator.Steps(sessionID)
	for _, step := range steps {
		mark := " "
		if step.Passed {
			mark = "x"
		}
		fmt.Printf("[%s] %2d (%s, %d pts) %s\n", mark, step.N, step.Kind, step.Weight, step.Prompt)
		if len(step.Options) > 0 {
			fmt.Printf("        options: %s\n", strings.Join(step.Options, " | "))
		}
	}
	fmt.Printf("score: %d / 25\n", points)
}
