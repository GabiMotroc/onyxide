package proj

import (
	"bytes"
	"strings"
	"testing"
)

func isolatedDataDir(t *testing.T) {
	t.Helper()
	t.Setenv("APPDATA", "")
	t.Setenv("HOME", t.TempDir())
}

func runProjCommandWithInput(t *testing.T, input string, args ...string) (string, string, error) {
	t.Helper()
	var out, errBuf bytes.Buffer
	Command.SetArgs(args)
	Command.SetOut(&out)
	Command.SetErr(&errBuf)
	Command.SetIn(strings.NewReader(input))
	err := Command.Execute()
	return out.String(), errBuf.String(), err
}

func seedProjects(t *testing.T) {
	t.Helper()
	if err := SaveProjects([]Project{
		{AppType: "rider", Location: "/a/b", Score: 1},
	}); err != nil {
		t.Fatalf("SaveProjects() error = %v", err)
	}
}

func TestClearConfirmYes(t *testing.T) {
	isolatedDataDir(t)
	seedProjects(t)

	if _, _, err := runProjCommandWithInput(t, "y\n", "clear"); err != nil {
		t.Fatalf("proj clear: %v", err)
	}

	projects, err := LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects() error = %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("LoadProjects() after clear = %v, want empty", projects)
	}
}

func TestClearConfirmAbort(t *testing.T) {
	isolatedDataDir(t)
	seedProjects(t)

	if _, _, err := runProjCommandWithInput(t, "n\n", "clear"); err != nil {
		t.Fatalf("proj clear (abort): %v", err)
	}

	projects, err := LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects() error = %v", err)
	}
	if len(projects) != 1 {
		t.Errorf("LoadProjects() after aborted clear = %v, want unchanged", projects)
	}
}

func TestClearForce(t *testing.T) {
	isolatedDataDir(t)
	seedProjects(t)

	if _, _, err := runProjCommandWithInput(t, "", "clear", "--force"); err != nil {
		t.Fatalf("proj clear --force: %v", err)
	}

	projects, err := LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects() error = %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("LoadProjects() after clear --force = %v, want empty", projects)
	}
}
