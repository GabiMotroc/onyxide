//go:build !windows

package deck

import (
	"os/exec"
	"strconv"
)

func appCommand(app, location string, terminal bool) *exec.Cmd {
	return shellCommand(strconv.Quote(app)+" "+strconv.Quote(location), terminal)
}

// shellCommand runs a command line from deck.json. There is no portable way to
// open a new terminal window here, so terminal is ignored outside Windows.
func shellCommand(line string, _ bool) *exec.Cmd {
	return exec.Command("sh", "-c", line)
}
