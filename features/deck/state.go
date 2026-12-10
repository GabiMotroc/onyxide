package deck

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"onyxide/store"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const stopWait = 5 * time.Second

// deckState is what a running deck publishes for `deck status` and `deck stop`.
type deckState struct {
	PID       int       `json:"pid"`
	Started   time.Time `json:"started"`
	Connected bool      `json:"connected"`
	Port      string    `json:"port,omitempty"`
	Firmware  int       `json:"firmware,omitempty"`
	Locked    bool      `json:"locked"`
}

// isDeckProcess is a variable so tests can stand in for the process list.
var isDeckProcess = processIsDeck

// published is this process's own state, kept so each change only names what changed.
var published deckState

func statePath() string {
	return filepath.Join(filepath.Dir(store.DataDir()), "deck.state.json")
}

// publishState writes atomically, so a reader never sees half a file.
func publishState(change func(*deckState)) {
	change(&published)
	if err := writeState(published); err != nil {
		log.Printf("could not save deck state: %v", err)
	}
}

func writeState(state deckState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	path := statePath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readRunningDeck returns the state of a deck that is really running. The process
// is checked too, because a crash leaves the file behind and Windows reuses PIDs.
func readRunningDeck() (deckState, bool) {
	data, err := os.ReadFile(statePath())
	if err != nil {
		return deckState{}, false
	}
	var state deckState
	if json.Unmarshal(data, &state) != nil || state.PID <= 0 {
		return deckState{}, false
	}
	if !isDeckProcess(state.PID) {
		return deckState{}, false
	}
	return state, true
}

// claimDeck makes this process the running deck, or says which one already is.
func claimDeck() error {
	if running, ok := readRunningDeck(); ok && running.PID != os.Getpid() {
		return fmt.Errorf("the deck is already running (PID %d), stop it with: onyxide deck stop", running.PID)
	}
	published = deckState{PID: os.Getpid(), Started: time.Now()}
	return writeState(published)
}

func releaseDeck() {
	if running, ok := readRunningDeck(); ok && running.PID != os.Getpid() {
		return
	}
	_ = os.Remove(statePath())
}

// stopRunningDeck returns false when there was nothing to stop.
func stopRunningDeck() (bool, error) {
	running, ok := readRunningDeck()
	if !ok {
		_ = os.Remove(statePath())
		return false, nil
	}
	if err := stopProcess(running.PID); err != nil {
		return true, fmt.Errorf("stopping PID %d: %w", running.PID, err)
	}
	deadline := time.Now().Add(stopWait)
	for isDeckProcess(running.PID) {
		if time.Now().After(deadline) {
			return true, errors.New("the deck did not stop in time")
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = os.Remove(statePath())
	return true, nil
}

func formatStatus(state deckState, running bool, autostart string) string {
	var b strings.Builder
	if running {
		fmt.Fprintf(&b, "Deck:       running (PID %d, since %s)\n", state.PID, state.Started.Format("Mon 15:04"))
		switch {
		case !state.Connected:
			b.WriteString("Board:      not connected\n")
		default:
			fmt.Fprintf(&b, "Board:      connected on %s, firmware %d\n", state.Port, state.Firmware)
		}
		if state.Locked {
			b.WriteString("PC:         locked, buttons are disabled\n")
		} else {
			b.WriteString("PC:         unlocked\n")
		}
	} else {
		b.WriteString("Deck:       not running, start it with: onyxide deck\n")
	}
	if autostart == "" {
		b.WriteString("Autostart:  off\n")
	} else {
		b.WriteString("Autostart:  on\n")
	}
	fmt.Fprintf(&b, "Config:     %s\n", configPath())
	fmt.Fprintf(&b, "Log:        %s\n", defaultLogPath())
	return b.String()
}
