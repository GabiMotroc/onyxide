//go:build !windows

package deck

import "syscall"

func stopProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}
