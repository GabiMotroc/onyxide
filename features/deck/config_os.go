package deck

import (
	"errors"
	"runtime"
)

// knownSystems are the values of runtime.GOOS that a button can override.
var knownSystems = []string{"windows", "linux", "darwin"}

// ButtonOverride changes a button on one system, so a single deck.json can be
// shared between machines. Only the fields that are set take effect.
type ButtonOverride struct {
	Label    string `json:"label,omitempty"`
	Sub      string `json:"sub,omitempty"`
	Color    string `json:"color,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Project  string `json:"project,omitempty"`
	App      string `json:"app,omitempty"`
	Run      string `json:"run,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Terminal *bool  `json:"terminal,omitempty"`
	Keys     string `json:"keys,omitempty"`
}

// forSystem returns the button as it applies on one system.
func (b Button) forSystem(goos string) Button {
	override := b.overrideFor(goos)
	b.Windows, b.Linux, b.MacOS = nil, nil, nil
	if override == nil {
		return b
	}
	// A new action replaces the old one rather than adding a second. Terminal stays:
	// swapping a command usually should not change whether it needs a window.
	if override.Project != "" || override.Run != "" || override.Keys != "" {
		b.Project, b.App, b.Run, b.Cwd, b.Keys = "", "", "", "", ""
	}
	setIfPresent(&b.Label, override.Label)
	setIfPresent(&b.Sub, override.Sub)
	setIfPresent(&b.Color, override.Color)
	setIfPresent(&b.Icon, override.Icon)
	setIfPresent(&b.Project, override.Project)
	setIfPresent(&b.App, override.App)
	setIfPresent(&b.Run, override.Run)
	setIfPresent(&b.Cwd, override.Cwd)
	setIfPresent(&b.Keys, override.Keys)
	if override.Terminal != nil {
		b.Terminal = *override.Terminal
	}
	return b
}

func (b Button) overrideFor(goos string) *ButtonOverride {
	switch goos {
	case "windows":
		return b.Windows
	case "linux":
		return b.Linux
	case "darwin":
		return b.MacOS
	}
	return nil
}

func setIfPresent(field *string, value string) {
	if value != "" {
		*field = value
	}
}

func (b Button) actionCount() int {
	count := 0
	for _, set := range []bool{b.Project != "", b.Run != "", b.Keys != ""} {
		if set {
			count++
		}
	}
	return count
}

// validate checks the button on every system, so a mistake in a Linux override
// shows up while editing on Windows too. Icon files can differ between machines,
// so only this system's icon has to exist.
func (b Button) validate() error {
	usable := false
	for _, goos := range knownSystems {
		resolved := b.forSystem(goos)
		switch resolved.actionCount() {
		case 0:
			continue
		case 1:
			usable = true
		default:
			return errors.New(`needs exactly one of "project", "run" or "keys"`)
		}
		if err := resolved.validateFields(); err != nil {
			return err
		}
		if goos == runtime.GOOS && resolved.Icon != "" {
			if _, err := loadIcon(resolved.Icon); err != nil {
				return err
			}
		}
	}
	if !usable {
		return errors.New(`needs exactly one of "project", "run" or "keys"`)
	}
	return nil
}

func (b Button) validateFields() error {
	if b.Label == "" {
		return errors.New("needs a label")
	}
	if b.Color != "" && !hexColor.MatchString(b.Color) {
		return errors.New("color " + b.Color + " must look like #2e7d32")
	}
	if b.Keys != "" {
		if _, err := parseKeys(b.Keys); err != nil {
			return err
		}
	}
	return nil
}

// forSystem drops buttons with nothing to do on this system.
func (c Config) forSystem(goos string) Config {
	pages := make([]Page, len(c.Pages))
	for i, page := range c.Pages {
		pages[i] = page
		if page.Buttons == nil {
			continue
		}
		buttons := make([]Button, 0, len(page.Buttons))
		for _, b := range page.Buttons {
			if resolved := b.forSystem(goos); resolved.actionCount() > 0 {
				buttons = append(buttons, resolved)
			}
		}
		pages[i].Buttons = buttons
	}
	c.Pages = pages
	return c
}
