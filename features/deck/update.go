package deck

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"time"
)

const (
	updateBaud      = 460800
	updateBlock     = 1024
	frameMarker     = 0xA5
	espImageMagic   = 0xE9
	maxFirmwareSize = 0x140000 // The size of the board's app partition.

	updateReadyTimeout = 20 * time.Second
	updateAckTimeout   = 3 * time.Second
	updateDoneTimeout  = 30 * time.Second
	updateMaxRetries   = 8
	updateRebootWait   = 20 * time.Second
)

// readFirmware rejects files that could not be firmware before anything is sent.
func readFirmware(path string) ([]byte, error) {
	image, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch {
	case len(image) == 0 || image[0] != espImageMagic:
		return nil, fmt.Errorf("%s is not an ESP32 firmware image", path)
	case len(image) > maxFirmwareSize:
		return nil, fmt.Errorf("%s is too large: %d bytes, the board has room for %d", path, len(image), maxFirmwareSize)
	}
	return image, nil
}

// encodeFrame builds one block: marker, sequence, length, data, then a CRC of the
// data. The board checks the CRC and asks for the block again if it does not match.
func encodeFrame(seq uint16, data []byte) []byte {
	frame := make([]byte, 0, 5+len(data)+4)
	frame = append(frame, frameMarker)
	frame = binary.LittleEndian.AppendUint16(frame, seq)
	frame = binary.LittleEndian.AppendUint16(frame, uint16(len(data)))
	frame = append(frame, data...)
	return binary.LittleEndian.AppendUint32(frame, crc32.ChecksumIEEE(data))
}

// waitFor returns the next message of one of the given types.
func (l *link) waitFor(timeout time.Duration, types ...string) (incoming, error) {
	deadline := time.After(timeout)
	for {
		select {
		case m := <-l.lines:
			for _, t := range types {
				if m.Type == t {
					return m, nil
				}
			}
		case err := <-l.readErr:
			return incoming{}, err
		case <-deadline:
			return incoming{}, errTimeout
		}
	}
}

var errTimeout = errors.New("timed out waiting for the board")

func (l *link) writeRaw(data []byte) error {
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	_, err := l.port.Write(data)
	return err
}

// sendFirmware moves an image to the board one block at a time, sending nothing
// more until each is acknowledged: the board cannot receive while writing to flash.
func sendFirmware(l *link, image []byte, progress func(done, total int)) error {
	sum := md5.Sum(image)
	start := map[string]any{"t": "ota", "size": len(image), "md5": hex.EncodeToString(sum[:]), "baud": updateBaud}
	if err := l.send(start); err != nil {
		return err
	}
	ready, err := l.waitFor(updateReadyTimeout, "ota_ready", "ota_fail")
	if err != nil {
		return fmt.Errorf("the board did not start the update (is its firmware too old? then flash once over USB): %w", err)
	}
	if ready.Type == "ota_fail" {
		return fmt.Errorf("the board refused the update: %s", ready.Message)
	}
	if l.setBaud != nil {
		if err := l.setBaud(updateBaud); err != nil {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}

	var seq uint16
	for done := 0; done < len(image); seq++ {
		end := min(done+updateBlock, len(image))
		if err := l.sendBlock(seq, image[done:end]); err != nil {
			return fmt.Errorf("at byte %d: %w", done, err)
		}
		done = end
		if progress != nil {
			progress(done, len(image))
		}
	}

	result, err := l.waitFor(updateDoneTimeout, "ota_done", "ota_fail")
	if err != nil {
		return err
	}
	if result.Type == "ota_fail" {
		return fmt.Errorf("the board rejected the image: %s", result.Message)
	}
	return nil
}

func (l *link) sendBlock(seq uint16, data []byte) error {
	frame := encodeFrame(seq, data)
	for attempt := 0; attempt <= updateMaxRetries; attempt++ {
		if err := l.writeRaw(frame); err != nil {
			return err
		}
		reply, err := l.waitFor(updateAckTimeout, "ota_ack", "ota_nak", "ota_fail")
		if errors.Is(err, errTimeout) {
			continue
		}
		if err != nil {
			return err
		}
		switch {
		case reply.Type == "ota_fail":
			return fmt.Errorf("the board stopped: %s", reply.Message)
		case reply.Type == "ota_ack" && reply.Seq == int(seq):
			return nil
		}
	}
	return fmt.Errorf("block %d failed after %d attempts", seq, updateMaxRetries+1)
}

// updateFirmware installs an image, then waits for the board to come back with it.
func updateFirmware(path, port string, report func(format string, args ...any)) error {
	image, err := readFirmware(path)
	if err != nil {
		return err
	}
	l, err := connect(port)
	if err != nil {
		return fmt.Errorf("could not reach the deck: %w (if `onyxide deck` is running, stop it first)", err)
	}
	report("board on %s is running firmware %d\n", l.name, l.firmware)

	lastPercent := -1
	err = sendFirmware(l, image, func(done, total int) {
		if percent := done * 100 / total / 10 * 10; percent != lastPercent {
			lastPercent = percent
			report("%3d%%\n", percent)
		}
	})
	l.close()
	if err != nil {
		return err
	}

	report("restarting the board\n")
	deadline := time.Now().Add(updateRebootWait)
	for time.Now().Before(deadline) {
		time.Sleep(time.Second)
		if l, err = connect(port); err == nil {
			report("board is back, running firmware %d\n", l.firmware)
			l.close()
			return nil
		}
	}
	return fmt.Errorf("the image was installed but the board did not answer afterwards: %w (recover over USB: hold BOOT, tap RST, release BOOT, then run flash.ps1 -Usb)", err)
}
