package deck

import (
	"errors"
	"fmt"
	"onyxide/features/app"
	"onyxide/features/proj"
	"os"
	"os/exec"
	"strings"
)

// runAction performs what a button was configured to do.
func runAction(b Button) error {
	switch {
	case b.Project != "":
		return openProject(b.Project, b.App)
	case b.Run != "":
		return runCommand(b)
	case b.Keys != "":
		keys, err := parseKeys(b.Keys)
		if err != nil {
			return err
		}
		return sendKeys(keys)
	}
	return errors.New("button has no action")
}

func openProject(location, appType string) error {
	projects, err := proj.LoadProjects()
	if err != nil {
		return err
	}
	p, ok := proj.FindExact(projects, location, appType)
	if !ok {
		return fmt.Errorf("no project at %s", location)
	}
	if strings.ContainsAny(p.AppType+p.Location, `"%`) {
		return fmt.Errorf("cannot safely launch %q %q", p.AppType, p.Location)
	}
	cmd := appCommand(p.AppType, p.Location, app.IsTerminal(p.AppType))
	if err := startDetached(cmd); err != nil {
		return fmt.Errorf("starting %s: %w", p.AppType, err)
	}
	return proj.RecordOpen(p.Location, p.AppType)
}

func runCommand(b Button) error {
	cmd := shellCommand(b.Run, b.Terminal)
	if b.Cwd != "" {
		if info, err := os.Stat(b.Cwd); err != nil || !info.IsDir() {
			return fmt.Errorf("cwd not found: %s", b.Cwd)
		}
		cmd.Dir = b.Cwd
	}
	return startDetached(cmd)
}

// startDetached starts cmd without waiting for it. The goroutine only collects
// the exit status so finished children do not linger.
func startDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
