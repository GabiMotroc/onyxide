//go:build !darwin || cgo

package deck

import (
	"strings"

	"go.bug.st/serial/enumerator"
)

// USB-serial chips used on CYD boards.
var bridgeVendors = map[string]bool{"1A86": true, "10C4": true}

func usbSerialPorts() ([]string, error) {
	details, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, err
	}
	var ports []string
	for _, d := range details {
		if d.IsUSB && bridgeVendors[strings.ToUpper(d.VID)] {
			ports = append(ports, d.Name)
		}
	}
	return ports, nil
}
