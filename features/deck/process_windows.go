//go:build windows

package deck

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	processQueryLimited = 0x1000
	stillActive         = 259
)

var (
	procOpenProcess        = kernel32.NewProc("OpenProcess")
	procCloseHandle        = kernel32.NewProc("CloseHandle")
	procGetExitCodeProcess = kernel32.NewProc("GetExitCodeProcess")
	procQueryFullImageName = kernel32.NewProc("QueryFullProcessImageNameW")
)

// processIsDeck checks the program too, since Windows reuses PIDs and stopping a
// stranger's process would be much worse than failing to stop the deck.
func processIsDeck(pid int) bool {
	handle, _, _ := procOpenProcess.Call(processQueryLimited, 0, uintptr(pid))
	if handle == 0 {
		return false
	}
	defer procCloseHandle.Call(handle)

	var exitCode uint32
	ok, _, _ := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&exitCode)))
	if ok == 0 || exitCode != stillActive {
		return false
	}
	buffer := make([]uint16, syscall.MAX_LONG_PATH)
	size := uint32(len(buffer))
	ok, _, _ = procQueryFullImageName.Call(handle, 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return false
	}
	return isDeckImage(syscall.UTF16ToString(buffer[:size]))
}

func isDeckImage(path string) bool {
	return strings.HasPrefix(strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:]), "onyxide")
}

func stopProcess(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Kill()
}
