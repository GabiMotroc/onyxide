//go:build windows

package deck

import (
	"syscall"
	"unsafe"
)

const (
	wtsCurrentServerHandle = 0
	wtsCurrentSession      = 0xFFFFFFFF
	wtsSessionInfoEx       = 25
	wtsActive              = 0
	wtsSessionStateUnlock  = 1
)

// wtsInfoEx is the start of WTSINFOEXW, enough to reach the session flags.
type wtsInfoEx struct {
	level     uint32
	_         uint32
	sessionID uint32
	state     int32
	flags     int32
}

var (
	wtsapi32            = syscall.NewLazyDLL("wtsapi32.dll")
	procWTSQuerySession = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory   = wtsapi32.NewProc("WTSFreeMemory")
)

// sessionLocked reports whether this Windows session is unavailable to its user:
// locked, disconnected, or switched away from. Anything other than a clear
// "active and unlocked" counts as locked, so a failure cannot leave the deck open.
func lockDetectionWarning() string {
	return ""
}

func sessionLocked() bool {
	var buffer *wtsInfoEx
	var size uint32
	ok, _, _ := procWTSQuerySession.Call(
		wtsCurrentServerHandle,
		wtsCurrentSession,
		wtsSessionInfoEx,
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 || buffer == nil {
		return true
	}
	defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(buffer)))
	if uintptr(size) < unsafe.Sizeof(*buffer) || buffer.level != 1 {
		return true
	}
	return buffer.state != wtsActive || buffer.flags != wtsSessionStateUnlock
}
