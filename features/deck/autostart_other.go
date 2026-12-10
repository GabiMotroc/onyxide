//go:build !windows

package deck

import "errors"

var errAutostartUnsupported = errors.New("starting at login is only supported on Windows")

func enableAutostart() (string, error) {
	return "", errAutostartUnsupported
}

func disableAutostart() error {
	return errAutostartUnsupported
}

func autostartStatus() (string, error) {
	return "", errAutostartUnsupported
}
