package deck

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCPUPercent(t *testing.T) {
	cases := []struct {
		name                             string
		prevIdle, prevTotal, idle, total uint64
		want                             int
	}{
		{"half busy", 100, 200, 150, 300, 50},
		{"idle", 0, 0, 100, 100, 0},
		{"full", 100, 100, 100, 200, 100},
		{"no time passed", 10, 100, 10, 100, -1},
		{"counter went back", 50, 100, 40, 200, -1},
		{"idle above total stays in range", 0, 0, 200, 100, 0},
	}
	for _, c := range cases {
		if got := cpuPercent(c.prevIdle, c.prevTotal, c.idle, c.total); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestLockMessageShowsOnlyTimeAndLoad(t *testing.T) {
	info := lockInfo{cpu: 42}
	now := time.Date(2026, 12, 10, 14, 5, 0, 0, time.UTC)
	msg := info.message(now)
	if msg["t"] != "lock" || msg["time"] != "14:05" || msg["date"] != "Thu 10 Dec" || msg["cpu"] != 42 {
		t.Errorf("message = %v", msg)
	}
	allowed := map[string]bool{"t": true, "time": true, "date": true, "cpu": true, "mem": true}
	for key := range msg {
		if !allowed[key] {
			t.Errorf("unexpected field %q on the lock screen", key)
		}
	}
}

func TestLockMessageOmitsUnknownCPU(t *testing.T) {
	info := lockInfo{cpu: -1}
	if _, found := info.message(time.Now())["cpu"]; found {
		t.Error("unknown CPU usage was sent")
	}
}

func TestLockInfoNeedsTwoSamples(t *testing.T) {
	info := lockInfo{}
	info.update()
	if info.cpu != -1 {
		t.Errorf("cpu after one sample = %d, want -1", info.cpu)
	}
}

func TestLockedDeckKeepsTimeUpdatingWithoutLeaking(t *testing.T) {
	isolatedDataDir(t)
	config, _ := recordingDeck(t)
	writeDeck(t, strings.Replace(config, `"Go"`, `"SecretProject"`, 1))
	d := openLiveDeck(t, true)

	// The first message arrives at once, and the timer sends another.
	d.waitForType("lock")
	second := d.waitForType("lock")
	data, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "Secret") {
		t.Errorf("lock message leaked a button name: %s", data)
	}
	if second.Time == "" || second.Date == "" {
		t.Errorf("lock message has no time: %+v", second)
	}
	d.expectNoPage()
}
