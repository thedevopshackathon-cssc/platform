package play

import (
	"testing"
	"time"
)

// The question lock: who may work on a question, how long a quiet driver keeps it, and when a teammate may take over.
func TestDriverLockTimings(t *testing.T) {
	service := &Service{}
	const team, question = "team-1", "night-shift"
	age := func(active time.Duration, seen time.Duration) {
		entry := service.drivers.entries[team+"/"+question]
		entry.lastActive = time.Now().Add(-active)
		entry.lastSeen = time.Now().Add(-seen)
	}

	// The first person to ask becomes the driver; a teammate waits, and cannot take over a driver who is right there.
	if !service.ClaimDriver(team, question, "alice", false, true).Driver {
		t.Fatal("a free question goes to whoever asks first")
	}
	state := service.ClaimDriver(team, question, "bob", false, false)
	if state.Driver || state.CanTakeOver || state.SecondsLeft <= 0 {
		t.Fatalf("bob must wait and cannot take over yet, got %+v", state)
	}
	if !service.DriverBusy(team, question, "bob") || service.DriverBusy(team, question, "alice") {
		t.Fatal("the list must show the question as in use for bob only")
	}
	if forced := service.ClaimDriver(team, question, "bob", true, false); forced.Driver {
		t.Fatal("a driver whose page is open cannot be taken over")
	}

	// Alice is thinking with her page open: she keeps it for ten minutes without typing, not eleven.
	age(9*time.Minute, 10*time.Second)
	if service.ClaimDriver(team, question, "bob", false, false).Driver {
		t.Fatal("9 minutes of thinking with the page open still holds the question")
	}
	age(11*time.Minute, 10*time.Second)
	if !service.ClaimDriver(team, question, "bob", false, false).Driver {
		t.Fatal("11 minutes without typing frees the question even with the page open")
	}

	// Bob is the driver now. His page closes: after a minute alice may take over, after three minutes it is free by itself.
	age(61*time.Second, 61*time.Second)
	state = service.ClaimDriver(team, question, "alice", false, false)
	if state.Driver || !state.CanTakeOver || state.SecondsLeft < 100 || state.SecondsLeft > 125 {
		t.Fatalf("after a silent minute alice may take over, with about 2 minutes left, got %+v", state)
	}
	if !service.ClaimDriver(team, question, "alice", true, false).Driver {
		t.Fatal("alice takes the question over")
	}
	if service.ClaimDriver(team, question, "bob", false, true).Driver {
		t.Fatal("bob lost it")
	}
	age(181*time.Second, 181*time.Second)
	if !service.ClaimDriver(team, question, "bob", false, false).Driver {
		t.Fatal("three silent minutes free the question without a take over")
	}

	// Only the driver can give it up.
	service.ReleaseDriver(team, question, "alice")
	if !service.DriverBusy(team, question, "alice") {
		t.Fatal("alice is not the driver, so her release changes nothing")
	}
	service.ReleaseDriver(team, question, "bob")
	if service.DriverBusy(team, question, "alice") {
		t.Fatal("bob released it")
	}
}
