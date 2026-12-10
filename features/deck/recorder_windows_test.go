//go:build windows

package deck

import (
	"os"
	"path/filepath"
	"testing"
)

// writeRecorderScript makes an "app" that writes its first argument to marker.
// The value stays quoted so the script itself does not act on characters like &.
func writeRecorderScript(t *testing.T, dir, marker string) string {
	t.Helper()
	script := filepath.Join(dir, "app.cmd")
	body := "@echo off\r\n>\"" + marker + "\" echo \"%~1\"\r\n"
	if err := os.WriteFile(script, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	return script
}

// A path with & must reach the app whole, not run as a second command.
func TestAppCommandKeepsShellCharactersInPath(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "opened.txt")
	injected := filepath.Join(dir, "injected.txt")
	script := writeRecorderScript(t, dir, marker)
	location := dir + `\a b&echo x>` + injected

	if err := startDetached(appCommand(script, location, false)); err != nil {
		t.Fatal(err)
	}
	got := waitForFile(t, marker)
	if want := "\"" + location + "\"\r\n"; got != want {
		t.Errorf("app received %q, want %q", got, want)
	}
	if _, err := os.Stat(injected); err == nil {
		t.Error("text from the path ran as a command")
	}
}

// A terminal button has to open its own window even though the deck has none.
func TestShellCommandStartsInNewWindow(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran.txt")
	line := `echo ran>"` + marker + `"& exit`
	if err := startDetached(shellCommand(line, true)); err != nil {
		t.Fatal(err)
	}
	waitForFile(t, marker)
}
