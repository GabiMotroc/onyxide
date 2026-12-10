package deck

import (
	"encoding/json"
	"errors"
	"fmt"
	"onyxide/store"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxButtons   = 16
	defaultRows  = 2
	defaultCols  = 3
	sourceOnyx   = "onyxide"
	defaultLimit = 6
)

// Config is the contents of deck.json, the only file needed to customize the deck.
type Config struct {
	Port    string  `json:"port,omitempty"`
	Rows    int     `json:"rows,omitempty"`
	Cols    int     `json:"cols,omitempty"`
	Display Display `json:"display"`
	Pages   []Page  `json:"pages"`
}

type Display struct {
	Rotation   int  `json:"rotation,omitempty"`
	Invert     bool `json:"invert,omitempty"`
	Brightness int  `json:"brightness,omitempty"`
}

// Page holds fixed buttons, or fills itself from Onyxide when Source is "onyxide".
type Page struct {
	Name    string   `json:"name"`
	Source  string   `json:"source,omitempty"`
	Limit   int      `json:"limit,omitempty"`
	Color   string   `json:"color,omitempty"`
	Buttons []Button `json:"buttons,omitempty"`
}

// Button does exactly one thing: Project, Run or Keys.
type Button struct {
	Label    string `json:"label"`
	Sub      string `json:"sub,omitempty"`
	Color    string `json:"color,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Project  string `json:"project,omitempty"`
	App      string `json:"app,omitempty"`
	Run      string `json:"run,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Terminal bool   `json:"terminal,omitempty"`
	Keys     string `json:"keys,omitempty"`
}

const sampleConfig = `{
  "rows": 2,
  "cols": 3,
  "display": { "rotation": 1, "invert": false, "brightness": 255 },
  "pages": [
    { "name": "Projects", "source": "onyxide", "limit": 12 },
    {
      "name": "Tools",
      "buttons": [
        { "label": "Lazygit",  "icon": "git",      "color": "#c2410c", "run": "lazygit", "terminal": true },
        { "label": "Terminal", "icon": "terminal", "color": "#374151", "run": "pwsh", "terminal": true },
        { "label": "Save",     "icon": "save",     "color": "#2e7d32", "keys": "ctrl+s" },
        { "label": "Commands", "icon": "command",  "color": "#6d28d9", "keys": "ctrl+shift+p" },
        { "label": "Prev",     "icon": "prev",     "color": "#0e7490", "keys": "media_prev" },
        { "label": "Next",     "icon": "next",     "color": "#0e7490", "keys": "media_next" }
      ]
    }
  ]
}
`

func configPath() string {
	return filepath.Join(store.DataDir(), "deck.json")
}

// LoadConfig reads and checks deck.json. A missing file is reported with
// os.ErrNotExist so callers can tell it apart from a broken one.
func LoadConfig() (Config, error) {
	data, err := os.ReadFile(configPath())
	if err != nil {
		return Config{}, err
	}
	return parseConfig(data)
}

func parseConfig(data []byte) (Config, error) {
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("deck.json: %w", err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("deck.json: %w", err)
	}
	return c, nil
}

func (c *Config) applyDefaults() {
	if c.Rows == 0 {
		c.Rows = defaultRows
	}
	if c.Cols == 0 {
		c.Cols = defaultCols
	}
	if c.Display.Rotation == 0 {
		c.Display.Rotation = 1
	}
	if c.Display.Brightness == 0 {
		c.Display.Brightness = 255
	}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (c *Config) validate() error {
	if c.Rows < 1 || c.Cols < 1 || c.Rows*c.Cols > maxButtons {
		return fmt.Errorf("rows x cols must be between 1 and %d buttons, got %d x %d", maxButtons, c.Rows, c.Cols)
	}
	if c.Display.Rotation != 1 && c.Display.Rotation != 3 {
		return fmt.Errorf("display.rotation must be 1 or 3, got %d", c.Display.Rotation)
	}
	if c.Display.Brightness < 1 || c.Display.Brightness > 255 {
		return fmt.Errorf("display.brightness must be 1-255, got %d", c.Display.Brightness)
	}
	if len(c.Pages) == 0 {
		return errors.New("needs at least one page")
	}
	for _, p := range c.Pages {
		if err := p.validate(); err != nil {
			return fmt.Errorf("page %q: %w", p.Name, err)
		}
	}
	return nil
}

func (p Page) validate() error {
	if p.Source != "" && p.Source != sourceOnyx {
		return fmt.Errorf(`unknown source %q (only "onyxide" exists)`, p.Source)
	}
	if p.Source == sourceOnyx && len(p.Buttons) > 0 {
		return errors.New(`use either "source" or "buttons", not both`)
	}
	if p.Color != "" && !hexColor.MatchString(p.Color) {
		return fmt.Errorf("color %q must look like #2e7d32", p.Color)
	}
	for _, b := range p.Buttons {
		if err := b.validate(); err != nil {
			return fmt.Errorf("button %q: %w", b.Label, err)
		}
	}
	return nil
}

func (b Button) validate() error {
	if b.Label == "" {
		return errors.New("needs a label")
	}
	if b.Color != "" && !hexColor.MatchString(b.Color) {
		return fmt.Errorf("color %q must look like #2e7d32", b.Color)
	}
	actions := 0
	for _, set := range []bool{b.Project != "", b.Run != "", b.Keys != ""} {
		if set {
			actions++
		}
	}
	if actions != 1 {
		return errors.New(`needs exactly one of "project", "run" or "keys"`)
	}
	if b.Keys != "" {
		if _, err := parseKeys(b.Keys); err != nil {
			return err
		}
	}
	if b.Icon != "" {
		if _, err := loadIcon(b.Icon); err != nil {
			return err
		}
	}
	return nil
}
