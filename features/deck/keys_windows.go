//go:build windows

package deck

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	inputKeyboard     = 1
	keyEventExtended  = 0x0001
	keyEventKeyUp     = 0x0002
	keyboardInputSize = unsafe.Sizeof(keyboardInput{})
)

// keyboardInput matches the Win32 INPUT struct for a keyboard event on 64-bit Windows.
type keyboardInput struct {
	inputType uint32
	_         [4]byte
	vk        uint16
	scan      uint16
	flags     uint32
	time      uint32
	extraInfo uintptr
	_         [8]byte
}

var procSendInput = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")

// sendKeys presses the keys in order, then releases them in reverse.
func sendKeys(keys []key) error {
	events := make([]keyboardInput, 0, len(keys)*2)
	for _, k := range keys {
		events = append(events, keyEvent(k, 0))
	}
	for i := len(keys) - 1; i >= 0; i-- {
		events = append(events, keyEvent(keys[i], keyEventKeyUp))
	}
	sent, _, callErr := procSendInput.Call(
		uintptr(len(events)),
		uintptr(unsafe.Pointer(&events[0])),
		keyboardInputSize,
	)
	if int(sent) != len(events) {
		return fmt.Errorf("SendInput sent %d of %d key events: %v", sent, len(events), callErr)
	}
	return nil
}

func keyEvent(k key, flags uint32) keyboardInput {
	if k.extended {
		flags |= keyEventExtended
	}
	return keyboardInput{inputType: inputKeyboard, vk: k.code, flags: flags}
}
