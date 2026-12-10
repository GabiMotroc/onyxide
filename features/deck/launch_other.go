//go:build !windows

package deck

import (
	"log"
	"os/exec"
	"strings"
	"syscall"
)

func appCommand(app, location string, terminal bool) *exec.Cmd {
	return shellCommand(shellQuote(app)+" "+shellQuote(location), terminal)
}

// shellCommand runs a command line from deck.json. Each command gets its own
// session, so stopping the deck does not close what it opened.
func shellCommand(line string, terminal bool) *exec.Cmd {
	args := []string{"sh", "-c", line}
	if terminal {
		if window := terminalWindow(line); window != nil {
			args = window
		} else {
			log.Printf("no terminal program found, running without a window: %s", line)
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// shellQuote keeps a value literal: inside single quotes the shell acts on nothing.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
