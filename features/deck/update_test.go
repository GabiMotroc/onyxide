package deck

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBoard follows the firmware's update protocol, with faults a test can inject.
type fakeBoard struct {
	conn         net.Conn
	reader       *bufio.Reader
	received     []byte
	frames       int
	corruptFrame int // Treat this frame as damaged (1-based).
	dropAckFrame int // Process this frame but lose its acknowledgement.
	wrongMD5     bool
	refuse       string
	baudsSet     []int
}

func (b *fakeBoard) reply(line string) {
	_, _ = b.conn.Write([]byte(line + "\n"))
}

func (b *fakeBoard) run() {
	b.reader = bufio.NewReader(b.conn)
	line, err := b.reader.ReadBytes('\n')
	if err != nil {
		return
	}
	var start struct {
		Size int    `json:"size"`
		MD5  string `json:"md5"`
	}
	if json.Unmarshal(line, &start) != nil {
		return
	}
	if b.refuse != "" {
		b.reply(`{"t":"ota_fail","m":"` + b.refuse + `"}`)
		return
	}
	b.reply(`{"t":"ota_ready"}`)

	expected := 0
	for len(b.received) < start.Size {
		header := make([]byte, 5)
		if _, err := io.ReadFull(b.reader, header); err != nil || header[0] != frameMarker {
			return
		}
		seq := int(binary.LittleEndian.Uint16(header[1:]))
		data := make([]byte, binary.LittleEndian.Uint16(header[3:]))
		crc := make([]byte, 4)
		if _, err := io.ReadFull(b.reader, data); err != nil {
			return
		}
		if _, err := io.ReadFull(b.reader, crc); err != nil {
			return
		}
		b.frames++
		if b.frames == b.corruptFrame || crc32.ChecksumIEEE(data) != binary.LittleEndian.Uint32(crc) {
			b.reply(`{"t":"ota_nak"}`)
			continue
		}
		if seq == expected {
			b.received = append(b.received, data...)
			expected++
		}
		if b.frames == b.dropAckFrame {
			continue
		}
		b.reply(`{"t":"ota_ack","seq":` + itoa(seq) + `}`)
	}
	sum := md5.Sum(b.received)
	if b.wrongMD5 || hex.EncodeToString(sum[:]) != start.MD5 {
		b.reply(`{"t":"ota_fail","m":"checksum mismatch"}`)
		return
	}
	b.reply(`{"t":"ota_done"}`)
}

func itoa(n int) string {
	data, _ := json.Marshal(n)
	return string(data)
}

func testImage(size int) []byte {
	image := make([]byte, size)
	for i := range image {
		image[i] = byte(i*7 + i/251)
	}
	image[0] = espImageMagic
	return image
}

func startUpdate(t *testing.T, board *fakeBoard) *link {
	t.Helper()
	pc, boardConn := net.Pipe()
	board.conn = boardConn
	l := &link{
		port:    pc,
		name:    "test",
		lines:   make(chan incoming, 16),
		readErr: make(chan error, 1),
		done:    make(chan struct{}),
		setBaud: func(baud int) error {
			board.baudsSet = append(board.baudsSet, baud)
			return nil
		},
	}
	go l.readLoop()
	go board.run()
	t.Cleanup(func() {
		l.close()
		_ = boardConn.Close()
	})
	return l
}

func TestSendFirmwareDeliversExactImage(t *testing.T) {
	image := testImage(3*updateBlock + 17)
	board := &fakeBoard{}
	l := startUpdate(t, board)

	var last int
	if err := sendFirmware(l, image, func(done, _ int) { last = done }); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(board.received, image) {
		t.Errorf("board received %d bytes that differ from the %d sent", len(board.received), len(image))
	}
	if last != len(image) {
		t.Errorf("progress ended at %d", last)
	}
	if len(board.baudsSet) != 1 || board.baudsSet[0] != updateBaud {
		t.Errorf("baud changes = %v", board.baudsSet)
	}
}

func TestSendFirmwareResendsDamagedBlock(t *testing.T) {
	image := testImage(3 * updateBlock)
	board := &fakeBoard{corruptFrame: 2}
	l := startUpdate(t, board)

	if err := sendFirmware(l, image, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(board.received, image) {
		t.Error("image differs after a resend")
	}
	if board.frames != 4 {
		t.Errorf("frames = %d, want 3 plus 1 resend", board.frames)
	}
}

func TestSendFirmwareLostAckDoesNotDuplicateBlock(t *testing.T) {
	image := testImage(3 * updateBlock)
	board := &fakeBoard{dropAckFrame: 2}
	l := startUpdate(t, board)

	if err := sendFirmware(l, image, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(board.received, image) {
		t.Errorf("image differs: got %d bytes, want %d", len(board.received), len(image))
	}
}

func TestSendFirmwareReportsBoardRejection(t *testing.T) {
	board := &fakeBoard{wrongMD5: true}
	l := startUpdate(t, board)

	err := sendFirmware(l, testImage(updateBlock), nil)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("err = %v", err)
	}
}

func TestSendFirmwareReportsRefusal(t *testing.T) {
	board := &fakeBoard{refuse: "not enough space"}
	l := startUpdate(t, board)

	err := sendFirmware(l, testImage(updateBlock), nil)
	if err == nil || !strings.Contains(err.Error(), "not enough space") {
		t.Errorf("err = %v", err)
	}
	if len(board.baudsSet) != 0 {
		t.Errorf("changed baud after a refusal: %v", board.baudsSet)
	}
}

func TestSendFirmwareNoticesLostConnection(t *testing.T) {
	pc, other := net.Pipe()
	l := &link{port: pc, name: "test", lines: make(chan incoming, 16), readErr: make(chan error, 1), done: make(chan struct{})}
	go l.readLoop()
	go func() {
		reader := bufio.NewReader(other)
		_, _ = reader.ReadBytes('\n')
		_, _ = other.Write([]byte(`{"t":"ota_ready"}` + "\n"))
		_ = other.Close()
	}()
	t.Cleanup(l.close)

	finished := make(chan error, 1)
	go func() { finished <- sendFirmware(l, testImage(updateBlock), nil) }()
	select {
	case err := <-finished:
		if err == nil {
			t.Error("sendFirmware succeeded after the connection was lost")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("sendFirmware hung after the connection was lost")
	}
}

func TestReadFirmwareRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if _, err := readFirmware(write("empty.bin", nil)); err == nil {
		t.Error("accepted an empty file")
	}
	if _, err := readFirmware(write("text.bin", []byte("not firmware"))); err == nil {
		t.Error("accepted a file without the image marker")
	}
	big := make([]byte, maxFirmwareSize+1)
	big[0] = espImageMagic
	if _, err := readFirmware(write("big.bin", big)); err == nil {
		t.Error("accepted an image larger than the partition")
	}
	good := testImage(100)
	if got, err := readFirmware(write("good.bin", good)); err != nil || !bytes.Equal(got, good) {
		t.Errorf("rejected a valid image: %v", err)
	}
	if _, err := readFirmware(filepath.Join(dir, "missing.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
}

func TestEncodeFrameLayout(t *testing.T) {
	frame := encodeFrame(0x0102, []byte{9, 8, 7})
	if len(frame) != 5+3+4 || frame[0] != frameMarker {
		t.Fatalf("frame = %x", frame)
	}
	if binary.LittleEndian.Uint16(frame[1:]) != 0x0102 || binary.LittleEndian.Uint16(frame[3:]) != 3 {
		t.Errorf("header = %x", frame[:5])
	}
	if binary.LittleEndian.Uint32(frame[8:]) != crc32.ChecksumIEEE([]byte{9, 8, 7}) {
		t.Errorf("crc = %x", frame[8:])
	}
}
