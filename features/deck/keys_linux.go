//go:build linux

package deck

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	uinputPath = "/dev/uinput"

	uiSetEvBit   = 0x40045564
	uiSetKeyBit  = 0x40045565
	uiDevCreate  = 0x5501
	evSyn        = 0
	evKey        = 1
	busUSB       = 3
	uinputNameLn = 80
	uinputAbsCnt = 64
	// A new input device takes a moment for the desktop to pick up, and key
	// presses sent before that are lost.
	uinputSettle = 400 * time.Millisecond
)

// linuxKeyCodes maps the Windows key codes used in keys.go to Linux KEY_ codes.
var linuxKeyCodes = buildLinuxKeyCodes()

func buildLinuxKeyCodes() map[uint16]uint16 {
	codes := map[uint16]uint16{
		0x11: 29, 0x10: 42, 0x12: 56, 0x5B: 125, // ctrl, shift, alt, win
		0x0D: 28, 0x1B: 1, 0x09: 15, 0x20: 57, 0x08: 14, // enter, esc, tab, space, backspace
		0x2D: 110, 0x2E: 111, 0x24: 102, 0x23: 107, 0x21: 104, 0x22: 109, // insert to pgdn
		0x26: 103, 0x28: 108, 0x25: 105, 0x27: 106, // arrows
		0xBD: 12, 0xBB: 13, 0xDB: 26, 0xDD: 27, 0xBA: 39, 0xDE: 40, 0xBC: 51, 0xBE: 52, 0xBF: 53, 0xDC: 43, 0xC0: 41, // punctuation
		0xB0: 163, 0xB1: 165, 0xB2: 166, 0xB3: 164, 0xAF: 115, 0xAE: 114, 0xAD: 113, // media
		'0': 11,
	}
	for digit := uint16(1); digit <= 9; digit++ {
		codes['0'+digit] = digit + 1
	}
	letters := map[byte]uint16{
		'A': 30, 'B': 48, 'C': 46, 'D': 32, 'E': 18, 'F': 33, 'G': 34, 'H': 35, 'I': 23,
		'J': 36, 'K': 37, 'L': 38, 'M': 50, 'N': 49, 'O': 24, 'P': 25, 'Q': 16, 'R': 19,
		'S': 31, 'T': 20, 'U': 22, 'V': 47, 'W': 17, 'X': 45, 'Y': 21, 'Z': 44,
	}
	for letter, code := range letters {
		codes[uint16(letter)] = code
	}
	for n := uint16(1); n <= 24; n++ {
		vk := 0x70 + n - 1
		switch {
		case n <= 10:
			codes[vk] = 58 + n
		case n <= 12:
			codes[vk] = 76 + n
		default:
			codes[vk] = 170 + n
		}
	}
	return codes
}

// uinputSetup is the legacy uinput_user_dev layout, supported by every kernel.
type uinputSetup struct {
	name         [uinputNameLn]byte
	bustype      uint16
	vendor       uint16
	product      uint16
	version      uint16
	ffEffectsMax uint32
	absmax       [uinputAbsCnt]int32
	absmin       [uinputAbsCnt]int32
	absfuzz      [uinputAbsCnt]int32
	absflat      [uinputAbsCnt]int32
}

type inputEvent struct {
	time  syscall.Timeval
	kind  uint16
	code  uint16
	value int32
}

func eventBytes(event *inputEvent) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(event)), unsafe.Sizeof(*event))
}

// virtualKeyboard is created once and kept: making one for each tap would lose
// the first keys while the desktop picks the device up.
var (
	keyboardMu   sync.Mutex
	keyboardFile *os.File
)

// sendKeys types through a virtual keyboard in the kernel, which works the same
// on Wayland and X11 without helper programs.
func sendKeys(keys []key) error {
	codes := make([]uint16, len(keys))
	for i, k := range keys {
		code, ok := linuxKeyCodes[k.code]
		if !ok {
			return fmt.Errorf("no Linux key for code %#x", k.code)
		}
		codes[i] = code
	}

	keyboardMu.Lock()
	defer keyboardMu.Unlock()
	if keyboardFile == nil {
		file, err := openVirtualKeyboard()
		if err != nil {
			return err
		}
		keyboardFile = file
		time.Sleep(uinputSettle)
	}
	for _, code := range codes {
		if err := writeKey(keyboardFile, code, 1); err != nil {
			return err
		}
	}
	for i := len(codes) - 1; i >= 0; i-- {
		if err := writeKey(keyboardFile, codes[i], 0); err != nil {
			return err
		}
	}
	return nil
}

func openVirtualKeyboard() (*os.File, error) {
	file, err := os.OpenFile(uinputPath, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("cannot use %s, run: onyxide deck doctor", uinputPath)
		}
		return nil, err
	}
	if err := setupVirtualKeyboard(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("creating virtual keyboard: %w", err)
	}
	return file, nil
}

func setupVirtualKeyboard(file *os.File) error {
	if err := ioctl(file, uiSetEvBit, evKey); err != nil {
		return err
	}
	for _, code := range linuxKeyCodes {
		if err := ioctl(file, uiSetKeyBit, uintptr(code)); err != nil {
			return err
		}
	}
	setup := uinputSetup{bustype: busUSB, vendor: 0x1209, product: 0xDEC0, version: 1}
	copy(setup.name[:], "Onyxide Deck")
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&setup)), unsafe.Sizeof(setup))
	if _, err := file.Write(raw); err != nil {
		return err
	}
	return ioctl(file, uiDevCreate, 0)
}

func ioctl(file *os.File, request, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), request, arg); errno != 0 {
		return errno
	}
	return nil
}

func writeKey(file *os.File, code uint16, value int32) error {
	if _, err := file.Write(eventBytes(&inputEvent{kind: evKey, code: code, value: value})); err != nil {
		return err
	}
	_, err := file.Write(eventBytes(&inputEvent{kind: evSyn}))
	return err
}
