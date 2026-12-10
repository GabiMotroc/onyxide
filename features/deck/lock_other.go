//go:build !windows && !linux

package deck

func lockDetectionWarning() string {
	return "this system cannot detect a locked screen, so the deck stays active when locked"
}

func sessionLocked() bool {
	return false
}
