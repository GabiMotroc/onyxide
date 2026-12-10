//go:build linux

package deck

import (
	"errors"
	"strings"
	"testing"
)

func TestSessionPropertiesLocked(t *testing.T) {
	cases := map[string]bool{
		"LockedHint=no\nActive=yes\n":  false,
		"LockedHint=yes\nActive=yes\n": true,
		"LockedHint=no\nActive=no\n":   true,
		"Active=yes\nLockedHint=no":    false,
		"":                             true,
		"LockedHint=no\n":              true,
		"garbage":                      true,
	}
	for input, want := range cases {
		if got := sessionPropertiesLocked(input); got != want {
			t.Errorf("sessionPropertiesLocked(%q) = %v, want %v", input, got, want)
		}
	}
}

func fakeLoginctl(t *testing.T, fake func(args ...string) (string, error)) {
	t.Helper()
	real := runLoginctl
	runLoginctl = fake
	t.Cleanup(func() { runLoginctl = real })
}

func TestLoginSessionPrefersEnvironment(t *testing.T) {
	t.Setenv("XDG_SESSION_ID", "42")
	fakeLoginctl(t, func(args ...string) (string, error) {
		t.Errorf("unexpected loginctl call: %v", args)
		return "", nil
	})
	if id, err := loginSession(); err != nil || id != "42" {
		t.Errorf("loginSession() = %q, %v", id, err)
	}
}

func TestLoginSessionFallsBackToDisplaySession(t *testing.T) {
	t.Setenv("XDG_SESSION_ID", "")
	fakeLoginctl(t, func(args ...string) (string, error) {
		if args[0] != "show-user" {
			t.Errorf("args = %v", args)
		}
		return "7\n", nil
	})
	if id, err := loginSession(); err != nil || id != "7" {
		t.Errorf("loginSession() = %q, %v", id, err)
	}
}

func TestLoginSessionWithoutGraphicalSessionFails(t *testing.T) {
	t.Setenv("XDG_SESSION_ID", "")
	fakeLoginctl(t, func(...string) (string, error) { return "\n", nil })
	if _, err := loginSession(); err == nil {
		t.Error("loginSession() succeeded with no session")
	}
}

// These run on any Linux machine with or without systemd, using a fake loginctl
// on PATH so that the check for loginctl passes.
func TestSessionLockedDecisions(t *testing.T) {
	dir := t.TempDir()
	writeExecutable(t, dir, "loginctl")
	t.Setenv("PATH", dir)
	t.Setenv("XDG_SESSION_ID", "42")

	fakeLoginctl(t, func(args ...string) (string, error) {
		if strings.Join(args, " ") != "show-session 42 -p LockedHint -p Active" {
			t.Errorf("args = %v", args)
		}
		return "LockedHint=no\nActive=yes\n", nil
	})
	if sessionLocked() {
		t.Error("unlocked session reported as locked")
	}

	fakeLoginctl(t, func(...string) (string, error) { return "LockedHint=yes\nActive=yes\n", nil })
	if !sessionLocked() {
		t.Error("locked session reported as unlocked")
	}

	fakeLoginctl(t, func(...string) (string, error) { return "", errors.New("logind is down") })
	if !sessionLocked() {
		t.Error("a failed query must count as locked")
	}
}

func TestWithoutLoginctlDeckStaysUsableAndWarns(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if sessionLocked() {
		t.Error("no systemd should not lock the deck forever")
	}
	if !strings.Contains(lockDetectionWarning(), "not found") {
		t.Errorf("warning = %q", lockDetectionWarning())
	}
}

func TestProcStatAndMeminfoOnThisMachine(t *testing.T) {
	if _, total, ok := readCPUTimes(); !ok || total == 0 {
		t.Errorf("readCPUTimes: total=%d ok=%v", total, ok)
	}
	if mem, ok := readMemoryPercent(); !ok || mem < 0 || mem > 100 {
		t.Errorf("readMemoryPercent = %d, %v", mem, ok)
	}
}

func TestParseProcStat(t *testing.T) {
	idle, total, ok := parseProcStat("cpu  100 0 50 800 50 0 0 0 0 0\ncpu0 1 2 3 4\n")
	if !ok || idle != 850 || total != 1000 {
		t.Errorf("idle=%d total=%d ok=%v", idle, total, ok)
	}
	for _, bad := range []string{"", "intr 1 2 3", "cpu  x y z w"} {
		if _, _, ok := parseProcStat(bad); ok {
			t.Errorf("parseProcStat(%q) succeeded", bad)
		}
	}
}

func TestParseMeminfo(t *testing.T) {
	mem, ok := parseMeminfo("MemTotal:  1000 kB\nMemFree: 100 kB\nMemAvailable:   250 kB\n")
	if !ok || mem != 75 {
		t.Errorf("mem=%d ok=%v", mem, ok)
	}
	if _, ok := parseMeminfo("MemTotal: 1000 kB\n"); ok {
		t.Error("parsed meminfo without MemAvailable")
	}
}
