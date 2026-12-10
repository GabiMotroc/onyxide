package deck

import (
	"runtime"
	"strings"
	"testing"
)

const sharedDeck = `{"pages":[{"name":"T","buttons":[
	{"label":"Term","run":"pwsh","terminal":true,"linux":{"run":"bash"}},
	{"label":"Herdr","windows":{"run":"herdr-app.exe"}},
	{"label":"Save","keys":"ctrl+s","linux":{"run":"save.sh","terminal":false,"label":"Save it"}},
	{"label":"Everywhere","run":"x"}
]}]}`

func buttonsOn(t *testing.T, goos string) []Button {
	t.Helper()
	raw, err := parseRawConfig([]byte(sharedDeck))
	if err != nil {
		t.Fatal(err)
	}
	return raw.forSystem(goos).Pages[0].Buttons
}

func TestOverrideAppliesOnlyOnItsSystem(t *testing.T) {
	windows := buttonsOn(t, "windows")
	linux := buttonsOn(t, "linux")

	if windows[0].Run != "pwsh" || !windows[0].Terminal {
		t.Errorf("windows terminal = %+v", windows[0])
	}
	if linux[0].Run != "bash" || !linux[0].Terminal {
		t.Errorf("linux terminal should keep its window: %+v", linux[0])
	}
}

func TestButtonWithoutActionOnASystemIsHidden(t *testing.T) {
	windows := buttonsOn(t, "windows")
	linux := buttonsOn(t, "linux")

	if len(windows) != 4 || windows[1].Label != "Herdr" {
		t.Errorf("windows buttons = %+v", windows)
	}
	if len(linux) != 3 {
		t.Errorf("linux buttons = %+v", linux)
	}
	for _, b := range linux {
		if b.Label == "Herdr" {
			t.Error("Windows-only button appears on Linux")
		}
	}
}

func TestNewActionReplacesTheOldOne(t *testing.T) {
	var save Button
	for _, b := range buttonsOn(t, "linux") {
		if b.Label == "Save it" {
			save = b
		}
	}
	if save.Keys != "" || save.Run != "save.sh" {
		t.Errorf("button keeps both actions: %+v", save)
	}
}

func TestOverrideWithoutActionKeepsTheAction(t *testing.T) {
	yes := true
	b := Button{Label: "A", Run: "x", Linux: &ButtonOverride{Label: "B", Terminal: &yes}}.forSystem("linux")
	if b.Run != "x" || b.Label != "B" || !b.Terminal {
		t.Errorf("button = %+v", b)
	}
}

func TestResolvedButtonsCarryNoOverrides(t *testing.T) {
	for _, b := range buttonsOn(t, "windows") {
		if b.Windows != nil || b.Linux != nil || b.MacOS != nil {
			t.Errorf("overrides left on %+v", b)
		}
	}
}

func TestParseConfigResolvesForThisSystem(t *testing.T) {
	c, err := parseConfig([]byte(sharedDeck))
	if err != nil {
		t.Fatal(err)
	}
	want := 3
	if runtime.GOOS == "windows" {
		want = 4
	}
	if got := len(c.Pages[0].Buttons); got != want {
		t.Errorf("buttons = %d, want %d", got, want)
	}
}

func TestOverrideMistakesAreCaughtOnAnySystem(t *testing.T) {
	cases := map[string]string{
		"bad key":       `{"label":"x","run":"a","linux":{"keys":"ctrl+nope"}}`,
		"bad color":     `{"label":"x","run":"a","linux":{"color":"red"}}`,
		"unknown field": `{"label":"x","run":"a","linux":{"typo":"y"}}`,
		"no action":     `{"label":"x","linux":{"label":"y"}}`,
		"no label":      `{"windows":{"run":"a"}}`,
		"two actions":   `{"label":"x","linux":{"run":"a","keys":"f1"}}`,
	}
	for name, button := range cases {
		t.Run(name, func(t *testing.T) {
			input := `{"pages":[{"name":"a","buttons":[` + button + `]}]}`
			if _, err := parseConfig([]byte(input)); err == nil {
				t.Errorf("parseConfig accepted %s", button)
			}
		})
	}
}

func TestIconOnAnotherSystemNeedNotExistHere(t *testing.T) {
	isolatedDataDir(t)
	other := "linux"
	if runtime.GOOS == "linux" {
		other = "windows"
	}
	input := `{"pages":[{"name":"a","buttons":[{"label":"x","run":"a","` + other + `":{"icon":"only-there"}}]}]}`
	if _, err := parseConfig([]byte(input)); err != nil {
		t.Errorf("rejected an icon from another machine: %v", err)
	}
}

func TestSampleConfigWorksOnEverySystem(t *testing.T) {
	raw, err := parseRawConfig([]byte(sampleConfig))
	if err != nil {
		t.Fatal(err)
	}
	for _, goos := range knownSystems {
		buttons := raw.forSystem(goos).Pages[1].Buttons
		if len(buttons) == 0 {
			t.Errorf("no tool buttons on %s", goos)
		}
		for _, b := range buttons {
			if strings.Contains(b.Run, "pwsh") && goos == "linux" {
				t.Errorf("Windows command on Linux: %+v", b)
			}
		}
	}
}
