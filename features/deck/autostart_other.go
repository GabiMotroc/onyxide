//go:build !windows && !linux

package deck

import "errors"

var errAutostartUnsupported = errors.New("starting at login is not supported on this system")

func enableAutostart() (string, error) {
	return "", errAutostartUnsupported
}

func disableAutostart() error {
	return errAutostartUnsupported
}

func autostartStatus() (string, error) {
	return "", errAutostartUnsupported
}
