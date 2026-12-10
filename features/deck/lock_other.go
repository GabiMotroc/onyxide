//go:build !windows

package deck

const lockDetectionSupported = false

func sessionLocked() bool {
	return false
}
