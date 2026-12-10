//go:build !windows

package deck

import "errors"

func sendKeys(_ []key) error {
	return errors.New("key shortcuts are only supported on Windows")
}
