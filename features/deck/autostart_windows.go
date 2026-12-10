//go:build windows

package deck

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	runKey   = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "OnyxideDeck"
)

// autostartCommand keeps the deck from showing a console window at login.
func autostartCommand(exe, logFile string) string {
	return fmt.Sprintf(`conhost.exe --headless "%s" deck --log "%s"`, exe, logFile)
}

func enableAutostart() (string, error) {
	if _, err := loadConfigOrHint(); errors.Is(err, errNoConfig) {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	command := autostartCommand(exe, defaultLogPath())
	out, err := exec.Command("reg", "add", runKey, "/v", runValue, "/t", "REG_SZ", "/d", command, "/f").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("reg add: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return command, nil
}

func disableAutostart() error {
	enabled, err := autostartStatus()
	if err != nil || enabled == "" {
		return err
	}
	out, err := exec.Command("reg", "delete", runKey, "/v", runValue, "/f").CombinedOutput()
	if err != nil {
		return fmt.Errorf("reg delete: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// autostartStatus returns the registered command, or "" when there is none.
func autostartStatus() (string, error) {
	out, err := exec.Command("reg", "query", runKey, "/v", runValue).CombinedOutput()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", nil // reg exits with an error when the value does not exist.
		}
		return "", err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if _, value, found := strings.Cut(line, "REG_SZ"); found {
			return strings.TrimSpace(value), nil
		}
	}
	return "", nil
}
