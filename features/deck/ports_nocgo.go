//go:build darwin && !cgo

package deck

import (
	"strings"

	"go.bug.st/serial"
)

// usbSerialPorts goes by port name here: reading USB details on macOS needs cgo,
// and Onyxide must still build without a C compiler.
func usbSerialPorts() ([]string, error) {
	all, err := serial.GetPortsList()
	if err != nil {
		return nil, err
	}
	var ports []string
	for _, name := range all {
		if strings.Contains(name, "usbserial") || strings.Contains(name, "SLAB_USBtoUART") {
			ports = append(ports, name)
		}
	}
	return ports, nil
}
