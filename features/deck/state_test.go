package deck

import (
	"os"
	"strings"
	"testing"
	"time"
)

// fakeProcesses makes the given PIDs count as running decks.
func fakeProcesses(t *testing.T, pids ...int) {
	t.Helper()
	real := isDeckProcess
	isDeckProcess = func(pid int) bool {
		for _, p := range pids {
			if p == pid {
				return true
			}
		}
		return false
	}
	t.Cleanup(func() { isDeckProcess = real })
}

func TestNothingRunningWithoutStateFile(t *testing.T) {
	isolatedDataDir(t)
	if _, ok := readRunningDeck(); ok {
		t.Error("found a deck with no state file")
	}
}

func TestLeftoverStateFromACrashIsNotRunning(t *testing.T) {
	isolatedDataDir(t)
	fakeProcesses(t)
	if err := writeState(deckState{PID: 4242}); err != nil {
		t.Fatal(err)
	}
	if _, ok := readRunningDeck(); ok {
		t.Error("a dead process counted as running")
	}
	if err := claimDeck(); err != nil {
		t.Errorf("a crash should not block the next start: %v", err)
	}
}

func TestBrokenStateFileIsNotRunning(t *testing.T) {
	isolatedDataDir(t)
	fakeProcesses(t, 4242)
	if err := writeState(deckState{PID: 4242}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath(), []byte("{broken"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, ok := readRunningDeck(); ok {
		t.Error("broken state counted as running")
	}
}

func TestSecondDeckRefusesToStart(t *testing.T) {
	isolatedDataDir(t)
	fakeProcesses(t, 4242)
	if err := writeState(deckState{PID: 4242, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	err := claimDeck()
	if err == nil || !strings.Contains(err.Error(), "4242") || !strings.Contains(err.Error(), "deck stop") {
		t.Errorf("err = %v", err)
	}
	if running, ok := readRunningDeck(); !ok || running.PID != 4242 {
		t.Error("the refused start replaced the running deck's state")
	}
}

func TestClaimAndReleaseOwnState(t *testing.T) {
	isolatedDataDir(t)
	fakeProcesses(t, os.Getpid())
	if err := claimDeck(); err != nil {
		t.Fatal(err)
	}
	if running, ok := readRunningDeck(); !ok || running.PID != os.Getpid() {
		t.Errorf("state = %+v, %v", running, ok)
	}
	releaseDeck()
	if _, err := os.Stat(statePath()); !os.IsNotExist(err) {
		t.Errorf("state file left behind: %v", err)
	}
}

func TestReleaseLeavesAnotherDecksState(t *testing.T) {
	isolatedDataDir(t)
	fakeProcesses(t, 4242)
	if err := writeState(deckState{PID: 4242}); err != nil {
		t.Fatal(err)
	}
	releaseDeck()
	if _, ok := readRunningDeck(); !ok {
		t.Error("removed another deck's state")
	}
}

func TestStopWithNothingRunning(t *testing.T) {
	isolatedDataDir(t)
	fakeProcesses(t)
	if err := writeState(deckState{PID: 4242}); err != nil {
		t.Fatal(err)
	}
	stopped, err := stopRunningDeck()
	if stopped || err != nil {
		t.Errorf("stopped=%v err=%v", stopped, err)
	}
	if _, err := os.Stat(statePath()); !os.IsNotExist(err) {
		t.Error("stale state file left behind")
	}
}

func TestLiveSessionPublishesItsState(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	fakeProcesses(t, os.Getpid())
	if err := claimDeck(); err != nil {
		t.Fatal(err)
	}
	d := startLiveDeck(t)

	state, ok := readRunningDeck()
	if !ok || !state.Connected || state.Port != "test" || state.Locked {
		t.Errorf("connected state = %+v, %v", state, ok)
	}

	d.locked.Store(true)
	d.waitForType("lock")
	time.Sleep(quietPeriod)
	if state, _ := readRunningDeck(); !state.Locked {
		t.Errorf("locked state = %+v", state)
	}

	d.locked.Store(false)
	d.waitForPage("P")
	time.Sleep(quietPeriod)
	if state, _ := readRunningDeck(); state.Locked {
		t.Errorf("unlocked state = %+v", state)
	}
}

func TestFormatStatus(t *testing.T) {
	started := time.Date(2026, 12, 10, 14, 5, 0, 0, time.UTC)
	cases := []struct {
		name      string
		state     deckState
		running   bool
		autostart string
		want      []string
	}{
		{"connected", deckState{PID: 9, Started: started, Connected: true, Port: "COM4", Firmware: 16}, true, "cmd",
			[]string{"PID 9", "Thu 14:05", "connected on COM4, firmware 16", "unlocked", "Autostart:  on"}},
		{"no board", deckState{PID: 9, Started: started}, true, "",
			[]string{"not connected", "Autostart:  off"}},
		{"locked", deckState{PID: 9, Started: started, Connected: true, Locked: true}, true, "",
			[]string{"PC:         locked"}},
		{"stopped", deckState{}, false, "cmd", []string{"not running", "Autostart:  on"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := formatStatus(c.state, c.running, c.autostart)
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("status is missing %q:\n%s", want, got)
				}
			}
		})
	}
}
