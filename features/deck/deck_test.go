package deck

import (
	"encoding/json"
	"onyxide/features/proj"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func isolatedDataDir(t *testing.T) {
	t.Helper()
	t.Setenv("APPDATA", "")
	t.Setenv("HOME", t.TempDir())
}

func TestSampleConfigIsValid(t *testing.T) {
	if _, err := parseConfig([]byte(sampleConfig)); err != nil {
		t.Fatalf("sample config: %v", err)
	}
}

func TestParseConfigRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":  `{"pages":[{"name":"a"}],"typo":1}`,
		"no pages":       `{"pages":[]}`,
		"too many":       `{"rows":5,"cols":5,"pages":[{"name":"a"}]}`,
		"two actions":    `{"pages":[{"name":"a","buttons":[{"label":"x","run":"a","keys":"a"}]}]}`,
		"no action":      `{"pages":[{"name":"a","buttons":[{"label":"x"}]}]}`,
		"no label":       `{"pages":[{"name":"a","buttons":[{"run":"a"}]}]}`,
		"bad color":      `{"pages":[{"name":"a","buttons":[{"label":"x","run":"a","color":"red"}]}]}`,
		"bad key":        `{"pages":[{"name":"a","buttons":[{"label":"x","keys":"ctrl+nope"}]}]}`,
		"unknown source": `{"pages":[{"name":"a","source":"other"}]}`,
		"bad rotation":   `{"display":{"rotation":2},"pages":[{"name":"a"}]}`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseConfig([]byte(input)); err == nil {
				t.Errorf("parseConfig(%s) succeeded, want an error", input)
			}
		})
	}
}

func TestParseConfigDefaults(t *testing.T) {
	c, err := parseConfig([]byte(`{"pages":[{"name":"a"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Rows != 2 || c.Cols != 3 || c.Display.Rotation != 1 || c.Display.Brightness != 255 {
		t.Errorf("defaults = %+v", c)
	}
}

func TestParseKeys(t *testing.T) {
	cases := map[string][]uint16{
		"ctrl+s":       {0x11, 'S'},
		"CTRL+Shift+P": {0x11, 0x10, 'P'},
		"f5":           {0x74},
		"f24":          {0x87},
		"alt+1":        {0x12, '1'},
		"media_next":   {0xB0},
	}
	for combo, want := range cases {
		keys, err := parseKeys(combo)
		if err != nil {
			t.Errorf("parseKeys(%q): %v", combo, err)
			continue
		}
		if len(keys) != len(want) {
			t.Errorf("parseKeys(%q) = %v, want %v", combo, keys, want)
			continue
		}
		for i := range want {
			if keys[i].code != want[i] {
				t.Errorf("parseKeys(%q)[%d] = %#x, want %#x", combo, i, keys[i].code, want[i])
			}
		}
	}
	for _, bad := range []string{"", "ctrl+", "f25", "f0", "f5x", "nope"} {
		if _, err := parseKeys(bad); err == nil {
			t.Errorf("parseKeys(%q) succeeded, want an error", bad)
		}
	}
}

func TestProjectName(t *testing.T) {
	cases := map[string]string{
		`C:\Work\Tools\Tools.sln`: "Tools",
		`H:\Projects\hardware\`:   "hardware",
		"/home/me/my.app":         "my",
		"/home/me/.config":        ".config",
		`C:\`:                     "C:",
	}
	for in, want := range cases {
		if got := projectName(in); got != want {
			t.Errorf("projectName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildScreensSplitsLongPages(t *testing.T) {
	cfg := Config{Rows: 2, Cols: 2, Pages: []Page{{
		Name: "All", Color: "#111111",
		Buttons: []Button{
			{Label: "1", Run: "a"}, {Label: "2", Run: "a"}, {Label: "3", Run: "a", Color: "#222222"},
			{Label: "4", Run: "a"}, {Label: "5", Run: "a"},
		},
	}}}
	screens := buildScreens(cfg, nil)
	if len(screens) != 2 || len(screens[0].Buttons) != 4 || len(screens[1].Buttons) != 1 {
		t.Fatalf("screens = %+v", screens)
	}
	if screens[0].Buttons[0].Color != "#111111" || screens[0].Buttons[2].Color != "#222222" {
		t.Errorf("page colour not applied correctly: %+v", screens[0].Buttons)
	}
	if cfg.Pages[0].Buttons[0].Color != "" {
		t.Error("buildScreens changed the config it was given")
	}
}

func TestBuildScreensUsesOnyxideOrderAndLimit(t *testing.T) {
	cfg := Config{Rows: 2, Cols: 3, Pages: []Page{{Name: "P", Source: sourceOnyx, Limit: 2}}}
	projects := []proj.Project{
		{AppType: "code", Location: "/a/top", Score: 9},
		{AppType: "rider", Location: "/a/next.sln", Score: 5},
		{AppType: "code", Location: "/a/low", Score: 1},
	}
	screens := buildScreens(cfg, projects)
	if len(screens) != 1 || len(screens[0].Buttons) != 2 {
		t.Fatalf("screens = %+v", screens)
	}
	b := screens[0].Buttons[1]
	if b.Label != "next" || b.Sub != "Rider" || b.Project != "/a/next.sln" || b.App != "rider" {
		t.Errorf("button = %+v", b)
	}
}

func TestEmptyPageStillHasAScreen(t *testing.T) {
	cfg := Config{Rows: 2, Cols: 3, Pages: []Page{{Name: "P", Source: sourceOnyx}}}
	if screens := buildScreens(cfg, nil); len(screens) != 1 || screens[0].Name != "P" {
		t.Errorf("screens = %+v", screens)
	}
}

func TestOpenProjectIsExactAndBumpsOnlyThatScore(t *testing.T) {
	isolatedDataDir(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "opened.txt")
	script := writeRecorderScript(t, dir, marker)

	projects := []proj.Project{
		{AppType: script, Location: "/p/foobar", Score: 9},
		{AppType: script, Location: "/p/foo", Score: 1},
	}
	if err := proj.SaveProjects(projects); err != nil {
		t.Fatal(err)
	}
	if err := openProject("/p/foo", script); err != nil {
		t.Fatalf("openProject: %v", err)
	}
	got := waitForFile(t, marker)
	if !strings.Contains(got, "/p/foo") || strings.Contains(got, "foobar") {
		t.Errorf("opened %q, want exactly /p/foo", got)
	}
	loaded, err := proj.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range loaded {
		want := 9
		if p.Location == "/p/foo" {
			want = 2
		}
		if p.Score != want {
			t.Errorf("%s score = %d, want %d", p.Location, p.Score, want)
		}
	}
}

func TestOpenProjectRejectsUnsafeCharacters(t *testing.T) {
	isolatedDataDir(t)
	if err := proj.SaveProjects([]proj.Project{{AppType: "code", Location: `/p/a"b`}}); err != nil {
		t.Fatal(err)
	}
	if err := openProject(`/p/a"b`, "code"); err == nil {
		t.Error("openProject accepted a quote in the path")
	}
}

func TestOpenProjectMissing(t *testing.T) {
	isolatedDataDir(t)
	if err := openProject("/nope", ""); err == nil {
		t.Error("openProject succeeded for an unknown project")
	}
}

func TestPageMessageSendsNoCommands(t *testing.T) {
	cfg := Config{Rows: 2, Cols: 3}
	screens := []screen{{Name: "P", Buttons: []Button{{
		Label: "Build", Run: "secret-run", Cwd: "secret-cwd", Project: "secret-project", Keys: "ctrl+s",
	}}}}
	data, err := json.Marshal(pageMessage(screens, 0, cfg, 7))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "secret") || strings.Contains(text, "ctrl+s") {
		t.Errorf("page message leaks an action: %s", text)
	}
	if !strings.Contains(text, `"rev":7`) || !strings.Contains(text, `"l":"Build"`) {
		t.Errorf("page message = %s", text)
	}
}

func TestWireTextFitsTheBoard(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"Build", 31, "Build"},
		{"abcdef", 3, "abc"},
		{"Café 日本", 31, "Caf? ??"},
		{"a\nb", 31, "a?b"},
	}
	for _, c := range cases {
		if got := wireText(c.in, c.max); got != c.want {
			t.Errorf("wireText(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

func TestLongestPageFitsTheBoardBuffer(t *testing.T) {
	const boardLineLimit = 4095
	// Quotes and & are the characters that grow the most once encoded.
	for _, char := range []string{`"`, "&", "日"} {
		long := strings.Repeat(char, 200)
		buttons := make([]Button, maxButtons)
		for i := range buttons {
			buttons[i] = Button{Label: long, Sub: long, Color: "#123456"}
		}
		data, err := encodeLine(pageMessage([]screen{{Name: long, Buttons: buttons}}, 0, Config{Rows: 4, Cols: 4}, 1<<40))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) > boardLineLimit {
			t.Errorf("page of %q is %d bytes, board accepts %d", char, len(data), boardLineLimit)
		}
	}
}

func TestEncodeLineEndsWithSingleNewline(t *testing.T) {
	data, err := encodeLine(map[string]any{"t": "a&b"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"t\":\"a&b\"}\n"; string(data) != want {
		t.Errorf("encodeLine = %q, want %q", data, want)
	}
}

func TestWriteSampleConfigKeepsExistingFile(t *testing.T) {
	isolatedDataDir(t)
	path, err := writeSampleConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := writeSampleConfig(); err == nil {
		t.Error("second init succeeded, want an error")
	}
	if data, _ := os.ReadFile(path); string(data) != "mine" {
		t.Errorf("deck.json was replaced: %q", data)
	}
}

func waitForFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return string(data)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s was never written", path)
	return ""
}
