package deck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"onyxide/features/proj"
	"os"
	"reflect"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	retryDelay   = 2 * time.Second
	pingInterval = 2 * time.Second
	toastMaxLen  = 38
	// How often to look for the PC being locked. Each tap also checks for itself.
	lockCheckInterval = 500 * time.Millisecond
	// How often the lock screen's clock and load are refreshed.
	lockInfoInterval = 2 * time.Second
	// Repeat taps on a button that starts something are treated as one tap.
	actionCooldown = 1500 * time.Millisecond
)

// isSessionLocked is a variable so tests can lock the "PC".
var isSessionLocked = sessionLocked

// session is the state of one connection to the board.
type session struct {
	link    *link
	cfg     Config
	screens []screen
	current int
	rev     int64
	icons   map[string]string
	// projects is the last list that read cleanly, so a half-written file cannot
	// make the tiles vanish.
	projects []proj.Project
	locked   bool
	started  map[string]time.Time
	info     lockInfo
}

// serve keeps the deck connected until ctx ends, reconnecting whenever the
// board is unplugged or not yet available.
func serve(ctx context.Context, portOverride string) error {
	lastStatus := ""
	for ctx.Err() == nil {
		cfg, err := LoadConfig()
		if err != nil {
			// Keep going: quitting here would leave the deck dead until it is restarted
			// by hand, all because of a typo that may be fixed a moment later.
			if status := err.Error(); status != lastStatus {
				log.Printf("waiting for a valid config: %v", err)
				lastStatus = status
			}
			sleep(ctx, retryDelay)
			continue
		}
		port := cfg.Port
		if portOverride != "" {
			port = portOverride
		}
		l, err := connect(port)
		if err != nil {
			// Only log changes: this repeats for as long as the board is unplugged.
			if status := err.Error(); status != lastStatus {
				log.Printf("waiting for deck: %v", err)
				lastStatus = status
			}
			sleep(ctx, retryDelay)
			continue
		}
		lastStatus = ""
		log.Printf("connected on %s, firmware %d", l.name, l.firmware)
		err = runSession(ctx, l, cfg)
		l.close()
		publishState(func(state *deckState) {
			state.Connected = false
			state.Port = ""
			state.Firmware = 0
		})
		if ctx.Err() == nil {
			log.Printf("connection lost: %v", err)
		}
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func runSession(ctx context.Context, l *link, cfg Config) error {
	s := &session{link: l, cfg: cfg, locked: isSessionLocked(), started: make(map[string]time.Time)}
	publishState(func(state *deckState) {
		state.Connected = true
		state.Port = l.name
		state.Firmware = l.firmware
		state.Locked = s.locked
	})
	s.info.update()
	s.rebuild()
	if err := s.sendState(); err != nil {
		return err
	}

	// Without events there is no settle timer to fire, so a nil channel is safe.
	var events chan fsnotify.Event
	var watchErrors chan error
	var watcher *changeWatcher
	checkInterval := safetyCheckInterval
	watcher, err := newChangeWatcher([]string{configPath(), proj.ProjectsPath()}, iconsDir())
	if err != nil {
		log.Printf("live updates fall back to checking every second: %v", err)
		checkInterval = pollOnlyInterval
	} else {
		defer watcher.close()
		events = watcher.watcher.Events
		watchErrors = watcher.watcher.Errors
	}

	snapshot := newFileSnapshot(configPath(), proj.ProjectsPath(), iconsDir())
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	check := time.NewTicker(checkInterval)
	defer check.Stop()
	settle := time.NewTimer(settleDelay)
	settle.Stop()
	defer settle.Stop()
	lockCheck := time.NewTicker(lockCheckInterval)
	defer lockCheck.Stop()
	infoTick := time.NewTicker(lockInfoInterval)
	defer infoTick.Stop()
	iconsTouched := false

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-l.readErr:
			return err
		case <-ping.C:
			if err := l.send(map[string]any{"t": "ping"}); err != nil {
				return err
			}
		case <-lockCheck.C:
			if err := s.refreshLock(); err != nil {
				return err
			}
		case <-infoTick.C:
			s.info.update()
			if !s.locked {
				continue
			}
			if err := l.send(s.info.message(time.Now())); err != nil {
				return err
			}
		case event, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			relevant, icon := watcher.classify(event)
			if !relevant {
				continue
			}
			iconsTouched = iconsTouched || icon
			settle.Reset(settleDelay)
		case err, ok := <-watchErrors:
			if !ok {
				watchErrors = nil
				continue
			}
			// Events may have been lost, so look at everything again.
			log.Printf("file watcher: %v", err)
			iconsTouched = true
			settle.Reset(settleDelay)
		case <-settle.C:
			snapshot.changed()
			force := iconsTouched
			iconsTouched = false
			if err := s.applyFileChange(force); err != nil {
				return err
			}
		case <-check.C:
			if !snapshot.changed() {
				continue
			}
			if err := s.applyFileChange(true); err != nil {
				return err
			}
		case m := <-l.lines:
			if err := s.handle(m); err != nil {
				return err
			}
		}
	}
}

// applyFileChange keeps the last good layout when a file is broken, so a typo
// in deck.json shows a message on the deck instead of blanking it.
func (s *session) applyFileChange(force bool) error {
	cfg, err := LoadConfig()
	if err != nil {
		log.Printf("keeping previous layout: %v", err)
		if s.locked {
			return nil
		}
		return s.sendResult(-1, false, "deck.json has an error")
	}
	displayChanged := cfg.Display != s.cfg.Display
	gridChanged := cfg.Rows != s.cfg.Rows || cfg.Cols != s.cfg.Cols
	s.cfg = cfg

	previous := s.screens
	s.rebuild()
	// Every tile tap saves a new score. Redrawing for that would wipe the
	// confirmation on the button just tapped, and could invalidate the next tap.
	if force || gridChanged || !reflect.DeepEqual(previous, s.screens) {
		log.Printf("layout updated")
		if err := s.sendScreen(); err != nil {
			return err
		}
	}
	if displayChanged {
		return s.sendDisplay()
	}
	return nil
}

func (s *session) rebuild() {
	projects, err := proj.LoadProjects()
	if err != nil {
		// The file may be mid-write, and finishing it triggers another change.
		log.Printf("keeping previous projects: %v", err)
	} else {
		s.projects = projects
	}
	s.screens = buildScreens(s.cfg, s.projects)
	s.icons = make(map[string]string)
	if s.current >= len(s.screens) {
		s.current = 0
	}
}

func (s *session) handle(m incoming) error {
	switch m.Type {
	case "hello":
		// The board restarted, so it needs everything again.
		return s.sendState()
	case "touch":
		if debugFlag {
			log.Printf("touch target=%d dx=%d dy=%d drift=%d dragged=%d z=%d fdx=%d ms=%d n=%d",
				m.Target, m.DX, m.DY, m.Drift, m.Dragged, m.Z, m.FirmDX, m.Millis, m.Samples)
		}
		return nil
	case "press":
		return s.press(m)
	case "nav":
		if err := s.refreshLock(); err != nil {
			return err
		}
		// Unlike a press, a slightly stale page change is harmless, and dropping
		// it would feel like a missed tap.
		if s.locked || len(s.screens) == 0 {
			return nil
		}
		step := 1
		if m.Dir < 0 {
			step = -1
		}
		s.current = (s.current + step + len(s.screens)) % len(s.screens)
		return s.sendScreen()
	}
	return nil
}

// refreshLock tells the board when the PC locks or unlocks.
func (s *session) refreshLock() error {
	locked := isSessionLocked()
	if locked == s.locked {
		return nil
	}
	s.locked = locked
	publishState(func(state *deckState) { state.Locked = locked })
	if locked {
		log.Printf("PC locked: deck disabled")
	} else {
		log.Printf("PC unlocked: deck enabled")
	}
	return s.sendState()
}

// sendState sends the board everything it should currently show.
func (s *session) sendState() error {
	if s.locked {
		return s.link.send(s.info.message(time.Now()))
	}
	if err := s.sendScreen(); err != nil {
		return err
	}
	return s.sendDisplay()
}

// actionKey identifies what a button starts. Key presses return "" because
// repeating them is normal, as with a volume button.
func actionKey(b Button) string {
	switch {
	case b.Project != "":
		return "project\x00" + b.Project + "\x00" + b.App
	case b.Run != "":
		return "run\x00" + b.Run + "\x00" + b.Cwd
	}
	return ""
}

func (s *session) press(m incoming) error {
	// The board's view can lag behind, so this decides from the PC's current state.
	if err := s.refreshLock(); err != nil {
		return err
	}
	if s.locked {
		log.Printf("ignored a tap: PC is locked")
		return nil
	}
	// A tap on a layout that has since changed may mean a different button now.
	if m.Rev != s.rev {
		return s.sendResult(-1, false, "Layout changed, tap again")
	}
	buttons := s.screens[s.current].Buttons
	if m.ID < 0 || m.ID >= len(buttons) {
		return nil
	}
	b := buttons[m.ID]
	key := actionKey(b)
	if key != "" && time.Since(s.started[key]) < actionCooldown {
		log.Printf("%s: ignored a repeat tap", b.Label)
		return s.sendResult(m.ID, true, "Already started")
	}
	if err := runAction(b); err != nil {
		log.Printf("%s: %v", b.Label, err)
		return s.sendResult(m.ID, false, shorten(err.Error()))
	}
	if key != "" {
		s.started[key] = time.Now()
	}
	log.Printf("%s: ok", b.Label)
	return s.sendResult(m.ID, true, "")
}

func shorten(text string) string {
	if len(text) <= toastMaxLen {
		return wireText(text, toastMaxLen)
	}
	return wireText(text, toastMaxLen-2) + ".."
}

func (s *session) sendResult(id int, ok bool, msg string) error {
	return s.link.send(map[string]any{"t": "res", "id": id, "ok": ok, "m": msg})
}

func (s *session) sendDisplay() error {
	return s.link.send(map[string]any{
		"t":   "disp",
		"rot": s.cfg.Display.Rotation,
		"inv": s.cfg.Display.Invert,
		"bri": s.cfg.Display.Brightness,
	})
}

func (s *session) sendScreen() error {
	if s.locked {
		return nil
	}
	s.rev++
	if err := s.link.send(pageMessage(s.screens, s.current, s.cfg, s.rev)); err != nil {
		return err
	}
	if s.current >= len(s.screens) {
		return nil
	}
	for id, b := range s.screens[s.current].Buttons {
		if b.Icon == "" {
			continue
		}
		data, err := s.iconData(b.Icon)
		if err != nil {
			log.Printf("%s: %v", b.Label, err)
			continue
		}
		msg := map[string]any{"t": "icon", "rev": s.rev, "id": id, "b": data}
		if err := s.link.send(msg); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) iconData(icon string) (string, error) {
	if data, ok := s.icons[icon]; ok {
		return data, nil
	}
	data, err := loadIcon(icon)
	if err != nil {
		return "", err
	}
	s.icons[icon] = data
	return data, nil
}

func pageMessage(screens []screen, current int, cfg Config, rev int64) map[string]any {
	type wireButton struct {
		Label string `json:"l"`
		Sub   string `json:"s,omitempty"`
		Color string `json:"c,omitempty"`
		Icon  bool   `json:"i,omitempty"`
	}
	name := "Deck"
	var buttons []Button
	if current < len(screens) {
		name = screens[current].Name
		buttons = screens[current].Buttons
	}
	wire := make([]wireButton, len(buttons))
	for i, b := range buttons {
		wire[i] = wireButton{Label: wireText(b.Label, 31), Sub: wireText(b.Sub, 23), Color: b.Color, Icon: b.Icon != ""}
	}
	return map[string]any{
		"t": "page", "rev": rev, "name": wireText(name, 23),
		"i": current, "n": len(screens),
		"rows": cfg.Rows, "cols": cfg.Cols,
		"btn": wire,
	}
}

// wireText fits text to what the board can store and draw: its fonts are ASCII only.
func wireText(text string, maxLen int) string {
	out := make([]byte, 0, min(len(text), maxLen))
	for _, r := range text {
		if len(out) == maxLen {
			break
		}
		if r < 0x20 || r > 0x7E {
			r = '?'
		}
		out = append(out, byte(r))
	}
	return string(out)
}

// writeSampleConfig creates deck.json and never replaces an existing one.
func writeSampleConfig() (string, error) {
	path := configPath()
	if err := os.MkdirAll(dirOf(path), 0755); err != nil {
		return path, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		return path, fmt.Errorf("%s already exists", path)
	}
	if err != nil {
		return path, err
	}
	defer f.Close()
	_, err = f.WriteString(sampleConfig)
	return path, err
}

func describeScreens(screens []screen) string {
	out, err := json.MarshalIndent(screens, "", "  ")
	if err != nil {
		return err.Error()
	}
	return string(out)
}
