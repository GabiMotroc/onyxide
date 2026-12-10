package proj

import (
	"fmt"
	"path/filepath"
	"strings"
)

// FindExact returns the highest-scoring project at exactly this location.
// Unlike FirstMatchingProject it never matches a longer path that merely
// contains the location. An empty appType accepts any app.
func FindExact(projects []Project, location, appType string) (Project, bool) {
	want := normalizeLocation(location)
	for _, p := range projects {
		if normalizeLocation(p.Location) != want {
			continue
		}
		if appType == "" || strings.EqualFold(p.AppType, appType) {
			return p, true
		}
	}
	return Project{}, false
}

// RecordOpen adds one to the score of the given project.
func RecordOpen(location, appType string) error {
	projects, err := LoadProjects()
	if err != nil {
		return err
	}
	want := normalizeLocation(location)
	for i := range projects {
		if normalizeLocation(projects[i].Location) == want && strings.EqualFold(projects[i].AppType, appType) {
			projects[i].Score++
			return SaveProjects(projects)
		}
	}
	return fmt.Errorf("no project at %s for %s", location, appType)
}

func normalizeLocation(location string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(location)))
}
