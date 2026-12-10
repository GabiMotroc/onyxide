//go:build windows

package deck

import (
	"testing"
	"time"
)

func TestRealStatsOnThisMachine(t *testing.T) {
	mem, ok := readMemoryPercent()
	if !ok || mem <= 0 || mem > 100 {
		t.Errorf("readMemoryPercent = %d, %v", mem, ok)
	}
	info := lockInfo{}
	info.update()
	time.Sleep(300 * time.Millisecond)
	info.update()
	if info.cpu < 0 || info.cpu > 100 {
		t.Errorf("cpu = %d", info.cpu)
	}
	t.Logf("real stats: cpu=%d%% mem=%d%%", info.cpu, mem)
}
