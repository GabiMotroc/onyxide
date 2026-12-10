package deck

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	// Saving can produce several events, and Onyxide truncates a file before
	// writing it, so wait for the writes to settle before reading.
	settleDelay = 100 * time.Millisecond
	// Watchers can miss events, for example on network drives. This catches those.
	safetyCheckInterval = 30 * time.Second
	// Used instead when the watcher cannot start at all.
	pollOnlyInterval = time.Second
)

// changeWatcher reports changes to the deck's files. It watches their folders,
// not the files, because many editors save by replacing the file.
type changeWatcher struct {
	watcher  *fsnotify.Watcher
	files    map[string]bool
	iconsDir string
}

func newChangeWatcher(files []string, icons string) (*changeWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	c := &changeWatcher{watcher: w, files: make(map[string]bool, len(files)), iconsDir: pathKey(icons)}

	dirs := map[string]bool{icons: true}
	for _, f := range files {
		c.files[pathKey(f)] = true
		dirs[filepath.Dir(f)] = true
	}
	for dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			_ = w.Close()
			return nil, err
		}
		if err := w.Add(dir); err != nil {
			_ = w.Close()
			return nil, err
		}
	}
	return c, nil
}

// classify says whether an event matters, and whether it touched an icon.
// Icons are separate because their contents are not part of the layout comparison.
func (c *changeWatcher) classify(event fsnotify.Event) (relevant, icon bool) {
	if event.Op == fsnotify.Chmod {
		return false, false
	}
	path := pathKey(event.Name)
	if c.files[path] {
		return true, false
	}
	if filepath.Dir(path) == c.iconsDir && strings.HasSuffix(path, ".png") {
		return true, true
	}
	return false, false
}

func (c *changeWatcher) close() {
	_ = c.watcher.Close()
}

// pathKey makes paths comparable, including on case-insensitive file systems.
func pathKey(path string) string {
	return strings.ToLower(filepath.Clean(path))
}

// fileSnapshot reports whether any of its files changed since the last check.
// It only backs up the watcher.
type fileSnapshot struct {
	files map[string]time.Time
}

func newFileSnapshot(paths ...string) *fileSnapshot {
	s := &fileSnapshot{files: make(map[string]time.Time, len(paths))}
	for _, p := range paths {
		s.files[p] = modTime(p)
	}
	return s
}

func (s *fileSnapshot) changed() bool {
	changed := false
	for p, last := range s.files {
		if t := modTime(p); !t.Equal(last) {
			s.files[p] = t
			changed = true
		}
	}
	return changed
}

func modTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
