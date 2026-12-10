package deck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// recordingDeck has one button that appends a line to a file each time it runs.
func recordingDeck(t *testing.T) (config, marker string) {
	t.Helper()
	marker = filepath.Join(t.TempDir(), "ran.txt")
	run := strings.ReplaceAll(fmt.Sprintf(`echo x>>"%s"`, marker), `\`, `\\`)
	run = strings.ReplaceAll(run, `"`, `\"`)
	return fmt.Sprintf(`{"pages":[{"name":"P","buttons":[{"label":"Go","run":"%s"},{"label":"Key","keys":"f24"}]},{"name":"Q","buttons":[{"label":"Other","run":"x"}]}]}`, run), marker
}

func runCount(marker string) int {
	data, err := os.ReadFile(marker)
	if err != nil {
		return 0
	}
	return strings.Count(string(data), "x")
}

func (d *liveDeck) waitForType(kind string) sentMessage {
	d.t.Helper()
	timeout := time.After(liveUpdateLimit)
	for {
		select {
		case m := <-d.sent:
			if m.Type == kind {
				return m
			}
		case <-timeout:
			d.t.Fatalf("no %q message within %v", kind, liveUpdateLimit)
		}
	}
}

func TestLockedAtStartSendsNoProjectNames(t *testing.T) {
	isolatedDataDir(t)
	config, _ := recordingDeck(t)
	writeDeck(t, config)
	d := openLiveDeck(t, true)

	d.waitForType("lock")
	d.expectNoPage()
}

func TestLockingHidesAndUnlockingRestores(t *testing.T) {
	isolatedDataDir(t)
	config, _ := recordingDeck(t)
	writeDeck(t, config)
	d := startLiveDeck(t)

	d.locked.Store(true)
	d.waitForType("lock")
	d.expectNoPage()

	d.locked.Store(false)
	d.waitForPage("P")
}

func TestPressWhileLockedDoesNothing(t *testing.T) {
	isolatedDataDir(t)
	config, marker := recordingDeck(t)
	writeDeck(t, config)
	d := openLiveDeck(t, false)
	page := d.waitForPage("P")

	// The lock happened since the last check, so only the check at tap time can catch it.
	d.locked.Store(true)
	d.press(page.Rev, 0)
	d.waitForType("lock")
	time.Sleep(quietPeriod)
	if got := runCount(marker); got != 0 {
		t.Errorf("button ran %d times while locked", got)
	}
}

func TestTapFromBeforeUnlockIsRejected(t *testing.T) {
	isolatedDataDir(t)
	config, marker := recordingDeck(t)
	writeDeck(t, config)
	d := openLiveDeck(t, false)
	page := d.waitForPage("P")

	d.locked.Store(true)
	d.waitForType("lock")
	d.locked.Store(false)
	d.waitForPage("P")

	d.press(page.Rev, 0)
	time.Sleep(quietPeriod)
	if got := runCount(marker); got != 0 {
		t.Errorf("stale tap ran the button %d times", got)
	}
}

func TestPageChangeWhileLockedIsIgnored(t *testing.T) {
	isolatedDataDir(t)
	config, _ := recordingDeck(t)
	writeDeck(t, config)
	d := openLiveDeck(t, false)
	page := d.waitForPage("P")

	d.locked.Store(true)
	d.send(fmt.Sprintf(`{"t":"nav","rev":%d,"dir":1}`, page.Rev))
	d.waitForType("lock")
	d.expectNoPage()

	d.locked.Store(false)
	d.waitForPage("P")
}

func TestFileChangeWhileLockedStaysHiddenUntilUnlock(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	d := startLiveDeck(t)

	d.locked.Store(true)
	d.waitForType("lock")
	writeDeck(t, strings.Replace(testDeck, `"name":"P"`, `"name":"Secret"`, 1))
	d.expectNoPage()

	writeDeck(t, `{"pages":[`)
	timeout := time.After(quietPeriod)
quiet:
	for {
		select {
		case m := <-d.sent:
			if m.Type == "res" {
				t.Fatalf("sent a message while locked: %+v", m)
			}
		case <-timeout:
			break quiet
		}
	}

	writeDeck(t, strings.Replace(testDeck, `"name":"P"`, `"name":"Secret"`, 1))
	time.Sleep(quietPeriod)
	d.locked.Store(false)
	d.waitForPage("Secret")
}

func TestBoardRestartWhileLockedGetsLockOnly(t *testing.T) {
	isolatedDataDir(t)
	config, _ := recordingDeck(t)
	writeDeck(t, config)
	d := openLiveDeck(t, true)
	d.waitForType("lock")

	d.send(`{"t":"hello","dev":"cyd-deck","fw":4}`)
	d.waitForType("lock")
	d.expectNoPage()
}

func TestRepeatTapsStartOneCommand(t *testing.T) {
	isolatedDataDir(t)
	config, marker := recordingDeck(t)
	writeDeck(t, config)
	d := openLiveDeck(t, false)
	page := d.waitForPage("P")

	for i := 0; i < 5; i++ {
		d.press(page.Rev, 0)
	}
	waitForFile(t, marker)
	time.Sleep(quietPeriod)
	if got := runCount(marker); got != 1 {
		t.Errorf("five quick taps ran the command %d times, want 1", got)
	}

	time.Sleep(actionCooldown)
	d.press(page.Rev, 0)
	deadline := time.Now().Add(liveUpdateLimit)
	for runCount(marker) != 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := runCount(marker); got != 2 {
		t.Errorf("tap after the cooldown: ran %d times, want 2", got)
	}
}

func TestActionKey(t *testing.T) {
	cases := []struct {
		name string
		a, b Button
		same bool
	}{
		{"same project", Button{Project: "/a", App: "code"}, Button{Project: "/a", App: "code"}, true},
		{"different app", Button{Project: "/a", App: "code"}, Button{Project: "/a", App: "rider"}, false},
		{"same run", Button{Run: "x", Cwd: "/a"}, Button{Run: "x", Cwd: "/a"}, true},
		{"different cwd", Button{Run: "x", Cwd: "/a"}, Button{Run: "x", Cwd: "/b"}, false},
	}
	for _, c := range cases {
		if got := actionKey(c.a) == actionKey(c.b); got != c.same {
			t.Errorf("%s: same = %v", c.name, got)
		}
	}
	if actionKey(Button{Keys: "volume_up"}) != "" {
		t.Error("key presses must be repeatable")
	}
}

func TestRealLockQueryAnswers(t *testing.T) {
	t.Logf("session locked: %v (detection supported: %v)", sessionLocked(), lockDetectionSupported)
}
