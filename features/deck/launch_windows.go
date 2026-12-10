//go:build windows

package deck

import (
	"fmt"
	"os/exec"
	"syscall"
)

const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// appCommand opens location in app. Everything goes through cmd.exe because
// editors are usually .cmd shims. The raw command line is set by hand, since Go's
// default quoting leaves characters like & exposed to cmd.exe.
//
// A terminal app gets its own window: the deck has no console to give it, and
// /k keeps that window open so a failure stays readable.
func appCommand(app, location string, terminal bool) *exec.Cmd {
	return shellCommand(fmt.Sprintf(`"%s" "%s"`, app, location), terminal)
}

// shellCommand runs a command line from deck.json.
func shellCommand(line string, terminal bool) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	if terminal {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine:       fmt.Sprintf(`cmd.exe /c start "" cmd.exe /k "%s"`, line),
			CreationFlags: createNewProcessGroup | createNoWindow,
		}
		return cmd
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       fmt.Sprintf(`cmd.exe /c "%s"`, line),
		CreationFlags: createNewProcessGroup | createNoWindow,
	}
	return cmd
}
