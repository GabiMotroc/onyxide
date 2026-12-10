package deck

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"go.bug.st/serial"
)

const (
	deviceName = "cyd-deck"
	baudRate   = 115200
	// A board that restarts when the port opens needs a moment before it answers.
	helloTimeout = 4 * time.Second
)

// incoming is a message from the board.
type incoming struct {
	Type string `json:"t"`
	Dev  string `json:"dev"`
	FW   int    `json:"fw"`
	Seq  int    `json:"seq"`
	// Message explains a failed update.
	Message string `json:"m"`
	Rev     int64  `json:"rev"`
	ID      int    `json:"id"`
	Dir     int    `json:"dir"`

	// Touch reports, logged with --debug to help diagnose how the panel behaves.
	Target  int `json:"target"`
	DX      int `json:"dx"`
	DY      int `json:"dy"`
	Drift   int `json:"drift"`
	Dragged int `json:"dragged"`
	Z       int `json:"z"`
	FirmDX  int `json:"fdx"`
	Millis  int `json:"ms"`
	Samples int `json:"n"`
}

// link is an open connection to a board that has identified itself.
type link struct {
	port    io.ReadWriteCloser
	name    string
	writeMu sync.Mutex
	lines   chan incoming
	readErr chan error
	done    chan struct{}
	closing sync.Once
	// firmware is the version the board reported when it connected.
	firmware int
	// setBaud changes the port's speed. It is nil when there is no real port.
	setBaud func(int) error
}

func candidatePorts(configured string) ([]string, error) {
	if configured != "" {
		return []string{configured}, nil
	}
	// Each candidate still has to answer with deviceName, so another ESP32 on the
	// same kind of chip is left alone.
	return usbSerialPorts()
}

// connect opens the first port with a deck on it.
func connect(configured string) (*link, error) {
	ports, err := candidatePorts(configured)
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, errors.New("no CYD found on USB")
	}
	var lastErr error
	for _, name := range ports {
		l, err := openLink(name)
		if err == nil {
			return l, nil
		}
		lastErr = fmt.Errorf("%s: %w", name, err)
	}
	return nil, lastErr
}

func openLink(name string) (*link, error) {
	// Holding DTR and RTS low keeps the auto-reset circuit from restarting the board.
	port, err := serial.Open(name, &serial.Mode{
		BaudRate:          baudRate,
		InitialStatusBits: &serial.ModemOutputBits{RTS: false, DTR: false},
	})
	if err != nil {
		return nil, err
	}
	l := &link{
		port:    port,
		name:    name,
		lines:   make(chan incoming, 16),
		readErr: make(chan error, 1),
		done:    make(chan struct{}),
		setBaud: func(baud int) error {
			return port.SetMode(&serial.Mode{BaudRate: baud})
		},
	}
	go l.readLoop()

	if err := l.handshake(); err != nil {
		l.close()
		return nil, err
	}
	return l, nil
}

func (l *link) handshake() error {
	deadline := time.After(helloTimeout)
	ask := time.NewTicker(500 * time.Millisecond)
	defer ask.Stop()
	if err := l.send(map[string]any{"t": "who"}); err != nil {
		return err
	}
	for {
		select {
		case m := <-l.lines:
			if m.Type == "hello" && m.Dev == deviceName {
				l.firmware = m.FW
				return nil
			}
		case err := <-l.readErr:
			return err
		case <-ask.C:
			if err := l.send(map[string]any{"t": "who"}); err != nil {
				return err
			}
		case <-deadline:
			return errors.New("no deck firmware answered")
		}
	}
}

// readLoop ignores lines that are not JSON, such as ESP32 boot messages.
func (l *link) readLoop() {
	scanner := bufio.NewScanner(l.port)
	for scanner.Scan() {
		var m incoming
		if json.Unmarshal(scanner.Bytes(), &m) == nil && m.Type != "" {
			select {
			case l.lines <- m:
			case <-l.done:
				return
			}
		}
	}
	err := scanner.Err()
	if err == nil {
		err = io.EOF
	}
	l.readErr <- err
}

func (l *link) send(msg any) error {
	data, err := encodeLine(msg)
	if err != nil {
		return err
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	_, err = l.port.Write(data)
	return err
}

// encodeLine writes one JSON line. HTML escaping is off because it would grow
// & < > to six bytes each, and the board has a fixed line limit.
func encodeLine(msg any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(msg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (l *link) close() {
	l.closing.Do(func() {
		close(l.done)
		_ = l.port.Close()
	})
}
