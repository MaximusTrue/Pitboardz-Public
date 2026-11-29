package ui

import (
	"strings"
	"testing"

	"github.com/MaximusTrue/PitBoardz/src/plugin"
)

type leaderboardTextRecorder struct {
	Renderer
	labels []string
}

func (recorder *leaderboardTextRecorder) Text(label string, xpos, ypos, size float32, justify int, color Color) {
	recorder.labels = append(recorder.labels, label)
}

func setupLeaderboardTest(t *testing.T) (*plugin.State, *leaderboardTextRecorder) {
	t.Helper()
	previousState, previousRenderer, previousRow := activeState, activeRenderer, leaderboardRowY
	t.Cleanup(func() {
		activeState, activeRenderer, leaderboardRowY = previousState, previousRenderer, previousRow
	})
	state := plugin.NewState(nil)
	recorder := &leaderboardTextRecorder{}
	activeState, activeRenderer = state, recorder
	return state, recorder
}

func TestLapRaceIncludesCurrentLap(t *testing.T) {
	state, recorder := setupLeaderboardTest(t)
	state.SessionNumLaps = 5
	state.SessionStateRaceClassification = 16
	for _, scenario := range []struct {
		lap  int
		want string
	}{
		{-1, "5"}, {0, "5"}, {1, "5"}, {2, "4"}, {3, "3"},
		{4, "2"}, {5, "1"}, {6, "Finished"}, {7, "Finished"},
	} {
		state.RaceClassEntryLap = scenario.lap
		recorder.labels = nil
		drawRaceLapsRemaining()
		if len(recorder.labels) != 1 || !strings.HasSuffix(recorder.labels[0], ": "+scenario.want) {
			t.Errorf("classification lap %d: labels=%v, want %s", scenario.lap, recorder.labels, scenario.want)
		}
	}
	// The game can end a rider's race before the nominal lap target is reached.
	for _, sessionState := range []int{512, 1024} {
		state.SessionStateRaceClassification = sessionState
		state.RaceClassEntryLap = 3
		recorder.labels = nil
		drawRaceLapsRemaining()
		if !strings.HasSuffix(recorder.labels[0], ": Finished") {
			t.Errorf("session state %d: labels=%v", sessionState, recorder.labels)
		}
	}
}

func TestTimedExpiryIgnoresGateAndClearsStaleBaseline(t *testing.T) {
	state, recorder := setupLeaderboardTest(t)
	state.SessionNumLaps = 1
	state.RaceSessionClockMS = 0
	state.SessionStateRaceClassification = 256
	state.LapIndex = 1
	drawTimedPlusLapsSessionDetails()
	if state.FirstZeroSeen != 0 || state.TimeExpired != 0 {
		t.Fatal("pre-start zero clock captured as expiry")
	}
	// A positive clock must also clear a previously captured expiry marker.
	state.FirstZeroSeen, state.LapAtZero = 1, 1
	state.SessionStateRaceClassification = 16
	state.RaceSessionClockMS = 1000
	drawTimedPlusLapsSessionDetails()
	if state.FirstZeroSeen != 0 || state.LapAtZero != -1 {
		t.Fatal("positive clock retained stale expiry baseline")
	}
	state.RaceSessionClockMS = -20 // The callback can skip exactly zero.
	state.LapIndex = 4
	recorder.labels = nil
	drawTimedPlusLapsSessionDetails()
	drawTimedPlusLapsSessionDetails()
	if state.ExpiryLapStart != 4 || state.LapsAfterExpiry != 0 || state.TimeExpired != 1 {
		t.Fatalf("wrong expiry baseline: start=%d, after=%d, expired=%d", state.ExpiryLapStart, state.LapsAfterExpiry, state.TimeExpired)
	}
	if recorder.labels[1] != " Laps remaining: 2" {
		t.Fatalf("expiry must include current lap and extra lap: %v", recorder.labels)
	}
}

func TestTimedExpiryBeforeFirstLapUsesZeroBaseline(t *testing.T) {
	state, _ := setupLeaderboardTest(t)
	state.SessionStateRaceClassification = 16
	state.RaceSessionClockMS = 0
	handleTimedPlusLapsExpiry()
	if state.ExpiryLapStart != 0 {
		t.Fatalf("expiry baseline=%d, want 0 so lap callbacks can advance the countdown", state.ExpiryLapStart)
	}
}

func TestTimedRaceCountsCurrentAndExtraLaps(t *testing.T) {
	state, recorder := setupLeaderboardTest(t)
	state.SessionNumLaps = 1
	for _, scenario := range []struct {
		completed int
		want      string
	}{{0, "2"}, {1, "1"}, {2, "Finished"}, {3, "Finished"}} {
		state.LapsAfterExpiry = scenario.completed
		recorder.labels = nil
		drawTimedPlusLapsRemainingLaps()
		if !strings.HasSuffix(recorder.labels[0], ": "+scenario.want) {
			t.Errorf("%d crossings after expiry: labels=%v, want %s", scenario.completed, recorder.labels, scenario.want)
		}
	}
}
