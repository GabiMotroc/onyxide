//go:build linux

package deck

import (
	"os"
	"strconv"
	"strings"
)

func readCPUTimes() (idle, total uint64, ok bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	return parseProcStat(string(data))
}

// parseProcStat reads the first line: user nice system idle iowait and so on.
func parseProcStat(content string) (idle, total uint64, ok bool) {
	line, _, _ := strings.Cut(content, "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for i, field := range fields[1:] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		total += value
		if i == 3 || i == 4 { // idle and iowait
			idle += value
		}
	}
	return idle, total, true
}

func readMemoryPercent() (int, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	return parseMeminfo(string(data))
}

func parseMeminfo(content string) (int, bool) {
	var total, available uint64
	var hasTotal, hasAvailable bool
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total, hasTotal = value, true
		case "MemAvailable:":
			available, hasAvailable = value, true
		}
	}
	if !hasTotal || !hasAvailable || total == 0 || available > total {
		return 0, false
	}
	return int((total - available) * 100 / total), true
}
