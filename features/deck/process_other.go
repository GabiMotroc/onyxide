//go:build !windows && !linux

package deck

import "syscall"

// processIsDeck can only tell that the process exists on this system.
func processIsDeck(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
