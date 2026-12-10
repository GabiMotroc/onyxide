//go:build linux

package deck

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func TestEveryKeyHasALinuxCode(t *testing.T) {
	for name, k := range namedKeys {
		if _, ok := linuxKeyCodes[k.code]; !ok {
			t.Errorf("key %q (%#x) has no Linux code", name, k.code)
		}
	}
	names := []string{"f1", "f10", "f11", "f12", "f13", "f24"}
	for c := 'a'; c <= 'z'; c++ {
		names = append(names, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		names = append(names, string(c))
	}
	for _, name := range names {
		k, ok := lookupKey(name)
		if !ok {
			t.Fatalf("lookupKey(%q) failed", name)
		}
		if _, ok := linuxKeyCodes[k.code]; !ok {
			t.Errorf("key %q (%#x) has no Linux code", name, k.code)
		}
	}
}

func TestLinuxKeyCodesAreCorrect(t *testing.T) {
	cases := map[string]uint16{
		"a": 30, "q": 16, "z": 44, "s": 31, "p": 25, "1": 2, "9": 10, "0": 11,
		"f1": 59, "f10": 68, "f11": 87, "f12": 88, "f13": 183, "f24": 194,
		"ctrl": 29, "shift": 42, "alt": 56, "win": 125, "enter": 28, "esc": 1,
		"media_next": 163, "media_prev": 165, "media_play": 164, "volume_up": 115, "mute": 113,
		"up": 103, "down": 108, "left": 105, "right": 106, "delete": 111,
	}
	for name, want := range cases {
		k, ok := lookupKey(name)
		if !ok {
			t.Fatalf("lookupKey(%q) failed", name)
		}
		if got := linuxKeyCodes[k.code]; got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
}

func TestUinputLayoutsMatchTheKernel(t *testing.T) {
	if size := unsafe.Sizeof(uinputSetup{}); size != 1116 {
		t.Errorf("uinput_user_dev is %d bytes, want 1116", size)
	}
	if size := unsafe.Sizeof(inputEvent{}); size != 24 {
		t.Errorf("input_event is %d bytes, want 24", size)
	}
}

func TestTerminalArgs(t *testing.T) {
	onlyThese := func(names ...string) func(string) bool {
		return func(name string) bool {
			for _, n := range names {
				if n == name {
					return true
				}
			}
			return false
		}
	}
	joined := func(args []string) string { return strings.Join(args, " ") }

	if got := joined(terminalArgs("ls", "", onlyThese("konsole", "xterm"))); !strings.HasPrefix(got, "konsole -e sh -c ls;") {
		t.Errorf("Kubuntu terminal = %q", got)
	}
	if got := joined(terminalArgs("ls", "", onlyThese("gnome-terminal"))); !strings.HasPrefix(got, "gnome-terminal -- sh -c") {
		t.Errorf("gnome = %q", got)
	}
	if got := joined(terminalArgs("ls", "kitty", onlyThese("kitty", "konsole"))); !strings.HasPrefix(got, "kitty sh -c") {
		t.Errorf("preferred terminal = %q", got)
	}
	if got := terminalArgs("ls", "", onlyThese()); got != nil {
		t.Errorf("no terminal = %v", got)
	}
}

func TestShellQuoteKeepsValuesLiteral(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "opened.txt")
	injected := filepath.Join(dir, "injected.txt")
	script := writeRecorderScript(t, dir, marker)
	location := `/p/it's a $HOME; touch ` + injected + ` & "x"`

	if err := startDetached(appCommand(script, location, false)); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(waitForFile(t, marker)); got != location {
		t.Errorf("app received %q, want %q", got, location)
	}
	if _, err := os.Stat(injected); err == nil {
		t.Error("text from the path ran as a command")
	}
}

func TestLaunchedCommandGetsItsOwnSession(t *testing.T) {
	cmd := shellCommand("true", false)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Error("a command opened by the deck would close with the deck")
	}
}

func TestAutostartUnit(t *testing.T) {
	unit := autostartUnit("/home/me/go/bin/onyxide", "/home/me/deck.log", "/usr/bin:/home/me/bin")
	for _, want := range []string{
		`ExecStart="/home/me/go/bin/onyxide" deck --log "/home/me/deck.log"`,
		`Environment="PATH=/usr/bin:/home/me/bin"`,
		"WantedBy=graphical-session.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit is missing %q:\n%s", want, unit)
		}
	}
}

func TestDoctorReportsWithoutFailing(t *testing.T) {
	var out bytes.Buffer
	runDoctor(&out)
	for _, want := range []string{"USB serial access", "brltty", "/dev/uinput", "terminal"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("doctor output is missing %q:\n%s", want, out.String())
		}
	}
}

func TestSendKeysExplainsMissingAccess(t *testing.T) {
	if _, err := exec.LookPath("true"); err != nil {
		t.Skip("no true program")
	}
	if uinputWritable() {
		t.Skip("this machine has uinput access, and the test must not type on it")
	}
	err := sendKeys([]key{{code: 'A'}})
	if err == nil || !strings.Contains(err.Error(), "onyxide deck doctor") {
		t.Errorf("err = %v", err)
	}
}
