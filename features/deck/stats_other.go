//go:build !windows && !linux

package deck

func readCPUTimes() (idle, total uint64, ok bool) {
	return 0, 0, false
}

func readMemoryPercent() (int, bool) {
	return 0, false
}
