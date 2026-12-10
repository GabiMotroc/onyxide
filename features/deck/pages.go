package deck

import (
	"onyxide/features/proj"
	"path/filepath"
	"strings"
)

// screen is one screenful of buttons. Long pages are split into several.
type screen struct {
	Name    string
	Buttons []Button
}

// buildScreens turns the config and the current Onyxide projects into screens.
func buildScreens(c Config, projects []proj.Project) []screen {
	perScreen := c.Rows * c.Cols
	var screens []screen
	for _, p := range c.Pages {
		buttons := p.Buttons
		if p.Source == sourceOnyx {
			buttons = projectButtons(p, projects)
		}
		if p.Color != "" {
			buttons = withDefaultColor(buttons, p.Color)
		}
		if len(buttons) == 0 {
			screens = append(screens, screen{Name: p.Name})
			continue
		}
		for start := 0; start < len(buttons); start += perScreen {
			end := min(start+perScreen, len(buttons))
			screens = append(screens, screen{Name: p.Name, Buttons: buttons[start:end]})
		}
	}
	return screens
}

// projectButtons relies on Onyxide keeping projects sorted by score.
func projectButtons(p Page, projects []proj.Project) []Button {
	limit := p.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	buttons := make([]Button, 0, min(limit, len(projects)))
	for _, pr := range projects {
		if len(buttons) == limit {
			break
		}
		style := styleForApp(pr.AppType)
		color := p.Color
		if color == "" {
			color = style.color
		}
		buttons = append(buttons, Button{
			Label:   projectName(pr.Location),
			Sub:     style.name,
			Color:   color,
			Icon:    projectIcon(pr.AppType, pr.Location),
			Project: pr.Location,
			App:     pr.AppType,
		})
	}
	return buttons
}

// projectName turns a path into a short label, e.g. C:\Work\Tools.sln -> Tools.
func projectName(location string) string {
	clean := strings.TrimRight(strings.ReplaceAll(location, `\`, "/"), "/")
	base := clean[strings.LastIndex(clean, "/")+1:]
	if ext := filepath.Ext(base); ext != "" && ext != base {
		base = strings.TrimSuffix(base, ext)
	}
	if base == "" {
		return location
	}
	return base
}

func withDefaultColor(buttons []Button, color string) []Button {
	out := make([]Button, len(buttons))
	copy(out, buttons)
	for i := range out {
		if out[i].Color == "" {
			out[i].Color = color
		}
	}
	return out
}
