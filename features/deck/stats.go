package deck

import "time"

// lockInfo is the only information shown while the PC is locked. It is kept to the
// time and overall load, because anyone can read a locked screen.
type lockInfo struct {
	idle, total uint64
	hasSample   bool
	cpu         int
}

// update takes a new CPU sample. Usage is measured between samples, so calling
// this while unlocked means the numbers are ready the moment the PC locks.
func (i *lockInfo) update() {
	idle, total, ok := readCPUTimes()
	if !ok {
		i.cpu = -1
		i.hasSample = false
		return
	}
	if i.hasSample {
		i.cpu = cpuPercent(i.idle, i.total, idle, total)
	} else {
		i.cpu = -1
	}
	i.idle, i.total, i.hasSample = idle, total, true
}

func cpuPercent(prevIdle, prevTotal, idle, total uint64) int {
	if total <= prevTotal || idle < prevIdle {
		return -1
	}
	spent := total - prevTotal
	idleSpent := min(idle-prevIdle, spent)
	return int((spent - idleSpent) * 100 / spent)
}

// message omits a stat the system cannot provide, and the board leaves it out.
func (i *lockInfo) message(now time.Time) map[string]any {
	msg := map[string]any{
		"t":    "lock",
		"time": now.Format("15:04"),
		"date": now.Format("Mon 2 Jan"),
	}
	if i.cpu >= 0 {
		msg["cpu"] = i.cpu
	}
	if mem, ok := readMemoryPercent(); ok {
		msg["mem"] = mem
	}
	return msg
}
