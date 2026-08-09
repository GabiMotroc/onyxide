package shell_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"onyxide/features/proj"
)

var (
	binDir  string
	binPath string
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "onyxide-e2e-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "creating temp dir:", err)
		os.Exit(1)
	}
	binDir = dir
	binPath = filepath.Join(dir, "onyxide"+exeSuffix())

	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = repoRoot()
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building onyxide: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func repoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("go.mod not found")
		}
		dir = parent
	}
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

type e2eEnv struct {
	home    string
	workdir string
	fakeBin string
}

// setupE2E isolates the environment: HOME points at a temp dir (APPDATA is
// cleared so store.DataDir() resolves the same way for the test process, the
// onyxide children, and the shell hooks). The onyxide binary built in TestMain
// and the test's fake app are both placed on PATH.
func setupE2E(t *testing.T) e2eEnv {
	t.Helper()
	home := t.TempDir()
	workdir := filepath.Join(home, "work")
	if err := os.MkdirAll(workdir, 0755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "test file"), []byte("x"), 0644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}
	fakeBin := filepath.Join(home, "bin")
	if err := os.MkdirAll(fakeBin, 0755); err != nil {
		t.Fatalf("mkdir fake bin: %v", err)
	}

	origPath := os.Getenv("PATH")
	t.Setenv("APPDATA", "")
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+fakeBin+string(os.PathListSeparator)+origPath)

	return e2eEnv{home: home, workdir: workdir, fakeBin: fakeBin}
}

// writeFakeApp creates an executable named "fakecode" that echoes its argv to
// stdout. The single-argument guarantee is asserted from the echoed output.
func writeFakeApp(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		script := "@echo off\r\necho FAKECODE_ARGS=%*\r\n"
		if err := os.WriteFile(filepath.Join(dir, "fakecode.bat"), []byte(script), 0644); err != nil {
			t.Fatalf("writing fakecode.bat: %v", err)
		}
		return
	}
	script := `#!/bin/sh
i=1
for a in "$@"; do
  printf 'FAKECODE_ARG%d=%s\n' "$i" "$a"
  i=$((i+1))
done
`
	if err := os.WriteFile(filepath.Join(dir, "fakecode"), []byte(script), 0755); err != nil {
		t.Fatalf("writing fakecode: %v", err)
	}
}

func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command(binPath, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("onyxide %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// recordedProject returns the recorded location of the fakecode project, or ""
// while it is not yet persisted.
func recordedProject(t *testing.T) string {
	t.Helper()
	projects, err := proj.LoadProjects()
	if err != nil {
		return ""
	}
	for _, p := range projects {
		if p.AppType == "fakecode" {
			return p.Location
		}
	}
	return ""
}

// assertOpenOutput checks the fake app received the whitespace path intact.
func assertOpenOutput(t *testing.T, out, location string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		want := "FAKECODE_ARGS=" + location
		if !strings.Contains(strings.ReplaceAll(out, `"`, ""), want) {
			t.Errorf("open output = %q, want it to contain %q", out, want)
		}
		return
	}
	want := "FAKECODE_ARG1=" + location
	if !strings.Contains(out, want) {
		t.Errorf("open output = %q, want it to contain %q (path passed as a single argument)", out, want)
	}
	if strings.Contains(out, "FAKECODE_ARG2=") {
		t.Errorf("open output = %q, path was split into multiple arguments", out)
	}
}

func assertSingleRecordedProject(t *testing.T) {
	t.Helper()
	projects, err := proj.LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].Score != 1 {
		t.Errorf("projects after open = %+v, want a single project with score 1", projects)
	}
}

// TestEndToEndZshHook drives the real zsh hook output: it evals `onyxide init
// zsh`, runs a quoted command through the preexec/precmd functions, then opens
// the recorded project and verifies the path arrived at the app as one arg.
func TestEndToEndZshHook(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not installed")
	}

	env := setupE2E(t)
	writeFakeApp(t, env.fakeBin)
	runCLI(t, "app", "add", "fakecode", "-t")

	script := fmt.Sprintf(`eval "$("$ONYXIDE_BIN" init zsh)"
_mycli_preexec 'fakecode "test file"'
_mycli_precmd
`)
	cmd := exec.Command("zsh", "-c", script)
	cmd.Dir = env.workdir
	cmd.Env = append(os.Environ(), "ONYXIDE_BIN="+binPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zsh hook run: %v\n%s", err, out)
	}

	location := filepath.Join(env.workdir, "test file")
	waitFor(t, "project recorded by hook", 10*time.Second, func() bool {
		return recordedProject(t) == location
	})

	out := runCLI(t, "open", "test file")
	assertOpenOutput(t, out, location)
	assertSingleRecordedProject(t)
}

// TestEndToEndPwshCLI runs the full chain through a real pwsh process. The
// -AddToHistoryHandler only fires in an interactive PSReadLine session, so the
// add step is invoked directly; this still validates pwsh->native argument
// passing for whitespace paths through onyxide (incl. cmd /c on Windows).
func TestEndToEndPwshCLI(t *testing.T) {
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("pwsh not installed")
	}

	env := setupE2E(t)
	writeFakeApp(t, env.fakeBin)

	initOut := runCLI(t, "init", "pwsh")
	if !strings.Contains(initOut, "AddToHistoryHandler") {
		t.Errorf("onyxide init pwsh output = %q, want it to wire the history handler", initOut)
	}

	script := `
$ErrorActionPreference = 'Stop'
& $env:ONYXIDE_BIN app add fakecode -t
& $env:ONYXIDE_BIN proj add --silent fakecode "test file"
& $env:ONYXIDE_BIN open "test file"
`
	cmd := exec.Command("pwsh", "-NoProfile", "-Command", script)
	cmd.Dir = env.workdir
	cmd.Env = append(os.Environ(), "ONYXIDE_BIN="+binPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pwsh CLI run: %v\n%s", err, out)
	}

	location := filepath.Join(env.workdir, "test file")
	waitFor(t, "project recorded via pwsh", 10*time.Second, func() bool {
		return recordedProject(t) == location
	})

	assertOpenOutput(t, string(out), location)
	assertSingleRecordedProject(t)
}
