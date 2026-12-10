//go:build linux

package deck

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const loginctlTimeout = 2 * time.Second

// runLoginctl is a variable so tests can stand in for systemd.
var runLoginctl = func(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), loginctlTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "loginctl", args...).Output()
	return string(out), err
}

// lockDetectionWarning explains when locking cannot be seen. Without systemd there
// is nothing to ask, and refusing every tap would make the deck unusable.
func lockDetectionWarning() string {
	if _, err := exec.LookPath("loginctl"); err != nil {
		return "loginctl not found, so the deck cannot see a locked screen and stays active when locked"
	}
	return "lock detection relies on the screen locker reporting to systemd-logind; check the deck hides itself when you lock, as some lockers do not report it"
}

// sessionLocked asks systemd-logind about this login session. A failed query
// counts as locked, so a failure cannot leave the deck open.
func sessionLocked() bool {
	if _, err := exec.LookPath("loginctl"); err != nil {
		return false
	}
	id, err := loginSession()
	if err != nil {
		return true
	}
	out, err := runLoginctl("show-session", id, "-p", "LockedHint", "-p", "Active")
	if err != nil {
		return true
	}
	return sessionPropertiesLocked(out)
}

// loginSession finds the session to watch. A deck started from a systemd user
// service has no XDG_SESSION_ID, so it falls back to the user's main session.
func loginSession() (string, error) {
	if id := os.Getenv("XDG_SESSION_ID"); id != "" {
		return id, nil
	}
	out, err := runLoginctl("show-user", strconv.Itoa(os.Getuid()), "-p", "Display", "--value")
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(out)
	if id == "" {
		return "", errors.New("no graphical session")
	}
	return id, nil
}

// sessionPropertiesLocked only reports unlocked for a clear "unlocked and active".
func sessionPropertiesLocked(properties string) bool {
	values := make(map[string]string)
	for _, line := range strings.Split(properties, "\n") {
		if key, value, found := strings.Cut(strings.TrimSpace(line), "="); found {
			values[key] = value
		}
	}
	return values["LockedHint"] != "no" || values["Active"] != "yes"
}
