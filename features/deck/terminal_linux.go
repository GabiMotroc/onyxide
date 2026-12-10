//go:build linux

package deck

import (
	"os"
	"os/exec"
)

// terminalPrograms is tried in order, after the user's $TERMINAL. Konsole comes
// first because it is what Kubuntu ships.
var terminalPrograms = []string{
	"konsole", "gnome-terminal", "kitty", "alacritty", "wezterm", "foot",
	"xfce4-terminal", "x-terminal-emulator", "xterm",
}

// terminalWindow opens the command in a new terminal window. The shell afterwards
// keeps that window open, so a failure stays readable.
func terminalWindow(line string) []string {
	return terminalArgs(line, os.Getenv("TERMINAL"), func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	})
}

func terminalArgs(line, preferred string, exists func(string) bool) []string {
	script := []string{"sh", "-c", line + `; exec "${SHELL:-sh}"`}
	candidates := terminalPrograms
	if preferred != "" {
		candidates = append([]string{preferred}, candidates...)
	}
	for _, name := range candidates {
		if !exists(name) {
			continue
		}
		switch name {
		case "gnome-terminal":
			return append([]string{name, "--"}, script...)
		case "wezterm":
			return append([]string{name, "start", "--"}, script...)
		case "kitty", "foot":
			return append([]string{name}, script...)
		}
		return append([]string{name, "-e"}, script...)
	}
	return nil
}
