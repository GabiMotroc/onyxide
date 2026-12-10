//go:build windows

package deck

import "testing"

func TestAutostartCommandQuotesPaths(t *testing.T) {
	got := autostartCommand(`C:\Program Files\o.exe`, `C:\My Logs\deck.log`)
	want := `conhost.exe --headless "C:\Program Files\o.exe" deck --log "C:\My Logs\deck.log"`
	if got != want {
		t.Errorf("command = %s", got)
	}
}
