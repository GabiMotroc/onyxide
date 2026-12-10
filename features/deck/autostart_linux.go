//go:build linux

package deck

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const autostartService = "onyxide-deck.service"

func autostartServicePath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "systemd", "user", autostartService), nil
}

// autostartUnit records PATH because a systemd service starts with a minimal one,
// which would stop it finding IDEs installed under the home folder.
func autostartUnit(exe, logFile, path string) string {
	return fmt.Sprintf(`[Unit]
Description=Onyxide touchscreen deck
After=graphical-session.target
PartOf=graphical-session.target

[Service]
ExecStart="%s" deck --log "%s"
Environment="PATH=%s"
Restart=on-failure
RestartSec=5

[Install]
WantedBy=graphical-session.target
`, exe, logFile, path)
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func enableAutostart() (string, error) {
	if _, err := loadConfigOrHint(); errors.Is(err, errNoConfig) {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	path, err := autostartServicePath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	unit := autostartUnit(exe, defaultLogPath(), os.Getenv("PATH"))
	if err := os.WriteFile(path, []byte(unit), 0644); err != nil {
		return "", err
	}
	if err := systemctl("daemon-reload"); err != nil {
		return "", err
	}
	if err := systemctl("enable", autostartService); err != nil {
		return "", err
	}
	return path, nil
}

func disableAutostart() error {
	path, err := autostartServicePath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := systemctl("disable", "--now", autostartService); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return systemctl("daemon-reload")
}

func autostartStatus() (string, error) {
	path, err := autostartServicePath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if systemctl("is-enabled", autostartService) != nil {
		return "", nil
	}
	return path, nil
}
