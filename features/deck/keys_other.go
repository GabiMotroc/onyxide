//go:build !windows && !linux

package deck

import "errors"

func sendKeys(_ []key) error {
	return errors.New("key shortcuts are not supported on this system")
}
