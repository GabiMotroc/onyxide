package deck

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"net"
	"onyxide/features/proj"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Well under safetyCheckInterval, so passing proves the watcher did the work.
const liveUpdateLimit = 3 * time.Second

// quietPeriod is long enough for a change to have settled and been sent.
const quietPeriod = 3 * settleDelay

const testDeck = `{"pages":[{"name":"P","source":"onyxide"},{"name":"T","buttons":[{"label":"One","run":"a"}]}]}`

type sentMessage struct {
	Type string `json:"t"`
	Name string `json:"name"`
	Rev  int64  `json:"rev"`
	M    string `json:"m"`
	Time string `json:"time"`
	Date string `json:"date"`
	Btn  []struct {
		Label string `json:"l"`
	} `json:"btn"`
}

// liveDeck runs a real session against real files, with a fake board on the wire.
type liveDeck struct {
	t      *testing.T
	sent   chan sentMessage
	dead   chan error
	board  net.Conn
	locked *atomic.Bool
}

func (d *liveDeck) send(line string) {
	d.t.Helper()
	if _, err := d.board.Write([]byte(line + "\n")); err != nil {
		d.t.Fatal(err)
	}
}

func (d *liveDeck) press(rev int64, id int) {
	d.t.Helper()
	d.send(fmt.Sprintf(`{"t":"press","rev":%d,"id":%d}`, rev, id))
}

// startLiveDeck runs an unlocked deck that has finished its first page.
func startLiveDeck(t *testing.T) *liveDeck {
	t.Helper()
	d := openLiveDeck(t, false)
	d.waitForPage("P")
	d.drain()
	return d
}

func openLiveDeck(t *testing.T, startLocked bool) *liveDeck {
	t.Helper()
	locked := &atomic.Bool{}
	locked.Store(startLocked)
	realCheck := isSessionLocked
	isSessionLocked = locked.Load
	t.Cleanup(func() { isSessionLocked = realCheck })

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	pc, board := net.Pipe()
	l := &link{
		port:    pc,
		name:    "test",
		lines:   make(chan incoming, 16),
		readErr: make(chan error, 1),
		done:    make(chan struct{}),
	}
	go l.readLoop()

	d := &liveDeck{t: t, sent: make(chan sentMessage, 256), dead: make(chan error, 1), board: board, locked: locked}
	go func() {
		scanner := bufio.NewScanner(board)
		scanner.Buffer(make([]byte, 0, 8192), 1<<16)
		for scanner.Scan() {
			var m sentMessage
			if json.Unmarshal(scanner.Bytes(), &m) == nil {
				d.sent <- m
			}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	go func() { d.dead <- runSession(ctx, l, cfg) }()
	t.Cleanup(func() {
		cancel()
		<-d.dead
		l.close()
		_ = board.Close()
	})
	return d
}

func (d *liveDeck) waitForPage(name string) sentMessage {
	d.t.Helper()
	timeout := time.After(liveUpdateLimit)
	for {
		select {
		case m := <-d.sent:
			if m.Type == "page" && m.Name == name {
				return m
			}
		case <-timeout:
			d.t.Fatalf("no %q page within %v", name, liveUpdateLimit)
		}
	}
}

// drain discards what was sent until the session has gone quiet.
func (d *liveDeck) drain() {
	for {
		select {
		case <-d.sent:
		case <-time.After(quietPeriod):
			return
		}
	}
}

func (d *liveDeck) expectNoPage() {
	d.t.Helper()
	timeout := time.After(quietPeriod)
	for {
		select {
		case m := <-d.sent:
			if m.Type == "page" {
				d.t.Fatalf("unexpected page sent: %+v", m)
			}
		case <-timeout:
			return
		}
	}
}

func writeDeck(t *testing.T, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(configPath()), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath(), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func saveProjects(t *testing.T, projects ...proj.Project) {
	t.Helper()
	if err := proj.SaveProjects(projects); err != nil {
		t.Fatal(err)
	}
}

func TestLiveDeckJSONEditUpdatesScreen(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	d := startLiveDeck(t)

	writeDeck(t, strings.Replace(testDeck, `"name":"P"`, `"name":"Renamed"`, 1))
	d.waitForPage("Renamed")
}

func TestLiveEditorReplacingTheFileIsDetected(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	d := startLiveDeck(t)

	tmp := configPath() + ".tmp"
	content := strings.Replace(testDeck, `"name":"P"`, `"name":"Swapped"`, 1)
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, configPath()); err != nil {
		t.Fatal(err)
	}
	d.waitForPage("Swapped")
}

func TestLiveScoreChangeAloneDoesNotRedraw(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	saveProjects(t, proj.Project{AppType: "code", Location: "/a", Score: 5}, proj.Project{AppType: "code", Location: "/b", Score: 1})
	d := startLiveDeck(t)

	saveProjects(t, proj.Project{AppType: "code", Location: "/a", Score: 6}, proj.Project{AppType: "code", Location: "/b", Score: 1})
	d.expectNoPage()
}

func TestLiveReorderUpdatesScreen(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	saveProjects(t, proj.Project{AppType: "code", Location: "/a", Score: 5}, proj.Project{AppType: "code", Location: "/b", Score: 1})
	d := startLiveDeck(t)

	saveProjects(t, proj.Project{AppType: "code", Location: "/a", Score: 5}, proj.Project{AppType: "code", Location: "/b", Score: 9})
	m := d.waitForPage("P")
	if len(m.Btn) != 2 || m.Btn[0].Label != "b" {
		t.Errorf("buttons = %+v, want b first", m.Btn)
	}
}

func TestLiveHalfWrittenProjectsKeepsTiles(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	saveProjects(t, proj.Project{AppType: "code", Location: "/a", Score: 5})
	d := startLiveDeck(t)

	if err := os.WriteFile(proj.ProjectsPath(), []byte(`[{"apptype":`), 0644); err != nil {
		t.Fatal(err)
	}
	d.expectNoPage()

	saveProjects(t, proj.Project{AppType: "code", Location: "/added", Score: 5})
	m := d.waitForPage("P")
	if len(m.Btn) != 1 || m.Btn[0].Label != "added" {
		t.Errorf("buttons = %+v", m.Btn)
	}
}

func TestLiveBrokenConfigWarnsThenRecovers(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	d := startLiveDeck(t)

	writeDeck(t, `{"pages":[`)
	timeout := time.After(liveUpdateLimit)
waiting:
	for {
		select {
		case m := <-d.sent:
			if m.Type == "page" {
				t.Fatalf("broken config sent a page: %+v", m)
			}
			if m.Type == "res" && strings.Contains(m.M, "error") {
				break waiting
			}
		case <-timeout:
			t.Fatal("no warning for the broken config")
		}
	}

	writeDeck(t, strings.Replace(testDeck, `"name":"P"`, `"name":"Fixed"`, 1))
	d.waitForPage("Fixed")
}

func TestLiveIconOverwriteResendsPage(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, `{"pages":[{"name":"P","buttons":[{"label":"One","run":"a","icon":"mine"}]}]}`)
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.NRGBA{A: 255})
	writeCustomIcon(t, "mine", img)
	d := startLiveDeck(t)

	img.Set(2, 2, color.NRGBA{A: 255})
	writeCustomIcon(t, "mine", img)
	d.waitForPage("P")
}

func TestLiveUnrelatedFileIsIgnored(t *testing.T) {
	isolatedDataDir(t)
	writeDeck(t, testDeck)
	d := startLiveDeck(t)

	if err := os.WriteFile(filepath.Join(filepath.Dir(configPath()), "apps.json"), []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	d.expectNoPage()
}

func TestClassify(t *testing.T) {
	dir := t.TempDir()
	c, err := newChangeWatcher([]string{filepath.Join(dir, "Deck.json")}, filepath.Join(dir, "icons"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()

	cases := []struct {
		name           string
		op             fsnotify.Op
		relevant, icon bool
	}{
		{filepath.Join(dir, "deck.json"), fsnotify.Write, true, false},
		{filepath.Join(dir, "other.json"), fsnotify.Write, false, false},
		{filepath.Join(dir, "deck.json"), fsnotify.Chmod, false, false},
		{filepath.Join(dir, "icons", "a.PNG"), fsnotify.Create, true, true},
		{filepath.Join(dir, "icons", "a.txt"), fsnotify.Create, false, false},
	}
	for _, tc := range cases {
		relevant, icon := c.classify(fsnotify.Event{Name: tc.name, Op: tc.op})
		if relevant != tc.relevant || icon != tc.icon {
			t.Errorf("classify(%s, %v) = %v, %v", tc.name, tc.op, relevant, icon)
		}
	}
}

func TestFileSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")
	s := newFileSnapshot(path)
	if s.changed() {
		t.Error("changed() with no file")
	}
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if !s.changed() {
		t.Error("changed() missed a new file")
	}
	if s.changed() {
		t.Error("changed() reported the same change twice")
	}
}
