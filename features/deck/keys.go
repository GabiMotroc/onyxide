package deck

import (
	"fmt"
	"strings"
)

// key is a Windows virtual-key code.
type key struct {
	code     uint16
	extended bool
}

var namedKeys = map[string]key{
	"ctrl": {code: 0x11}, "control": {code: 0x11},
	"shift": {code: 0x10},
	"alt":   {code: 0x12},
	"win":   {code: 0x5B, extended: true},

	"enter": {code: 0x0D}, "return": {code: 0x0D},
	"esc": {code: 0x1B}, "escape": {code: 0x1B},
	"tab": {code: 0x09}, "space": {code: 0x20},
	"backspace": {code: 0x08},

	"insert": {code: 0x2D, extended: true},
	"delete": {code: 0x2E, extended: true}, "del": {code: 0x2E, extended: true},
	"home": {code: 0x24, extended: true}, "end": {code: 0x23, extended: true},
	"pgup": {code: 0x21, extended: true}, "pgdn": {code: 0x22, extended: true},
	"up": {code: 0x26, extended: true}, "down": {code: 0x28, extended: true},
	"left": {code: 0x25, extended: true}, "right": {code: 0x27, extended: true},

	"-": {code: 0xBD}, "=": {code: 0xBB}, "[": {code: 0xDB}, "]": {code: 0xDD},
	";": {code: 0xBA}, "'": {code: 0xDE}, ",": {code: 0xBC}, ".": {code: 0xBE},
	"/": {code: 0xBF}, `\`: {code: 0xDC}, "`": {code: 0xC0},

	"media_next": {code: 0xB0, extended: true}, "media_prev": {code: 0xB1, extended: true},
	"media_stop": {code: 0xB2, extended: true}, "media_play": {code: 0xB3, extended: true},
	"volume_up": {code: 0xAF, extended: true}, "volume_down": {code: 0xAE, extended: true},
	"mute": {code: 0xAD, extended: true},
}

// parseKeys reads a shortcut such as "ctrl+shift+p".
func parseKeys(combo string) ([]key, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(combo)), "+")
	keys := make([]key, 0, len(parts))
	for _, part := range parts {
		k, ok := lookupKey(strings.TrimSpace(part))
		if !ok {
			return nil, fmt.Errorf("unknown key %q in %q", part, combo)
		}
		keys = append(keys, k)
	}
	return keys, nil
}

func lookupKey(name string) (key, bool) {
	if k, ok := namedKeys[name]; ok {
		return k, true
	}
	if len(name) == 1 {
		c := name[0]
		if c >= 'a' && c <= 'z' {
			return key{code: uint16(c - 'a' + 'A')}, true
		}
		if c >= '0' && c <= '9' {
			return key{code: uint16(c)}, true
		}
	}
	var n int
	if _, err := fmt.Sscanf(name, "f%d", &n); err == nil && n >= 1 && n <= 24 && name == fmt.Sprintf("f%d", n) {
		return key{code: uint16(0x70 + n - 1)}, true
	}
	return key{}, false
}
