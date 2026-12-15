package items

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/logging"
)

type bluetoothDevice struct {
	name, kind string
}

type bluetoothReading struct {
	powered   bool
	connected []bluetoothDevice
}

// system_profiler needs no extra tools or permissions and answers in a fraction of a second.
func (item BluetoothItem) read(ctx context.Context) (bluetoothReading, error) {
	ctx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	output, err := item.command.Run(ctx, "/usr/sbin/system_profiler", "SPBluetoothDataType", "-json", "-detailLevel", "mini")
	if err != nil {
		return bluetoothReading{}, fmt.Errorf("bluetooth: read devices: %w", err)
	}
	return parseBluetooth(output)
}

func parseBluetooth(output string) (bluetoothReading, error) {
	var report struct {
		Controllers []struct {
			Properties struct {
				State string `json:"controller_state"`
			} `json:"controller_properties"`
			Connected []map[string]struct {
				Kind string `json:"device_minorType"`
			} `json:"device_connected"`
		} `json:"SPBluetoothDataType"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		return bluetoothReading{}, fmt.Errorf("bluetooth: parse devices: %w: output=%q", err, logging.Excerpt(output))
	}
	if len(report.Controllers) == 0 {
		return bluetoothReading{}, errors.New("bluetooth: no controller reported")
	}
	controller := report.Controllers[0]
	var reading bluetoothReading
	switch controller.Properties.State {
	case "attrib_on":
		reading.powered = true
	case "attrib_off":
		return reading, nil
	default:
		return reading, fmt.Errorf("bluetooth: unrecognized controller state %q", controller.Properties.State)
	}
	for _, entry := range controller.Connected {
		for name, device := range entry {
			reading.connected = append(reading.connected, bluetoothDevice{name: name, kind: device.Kind})
		}
	}
	// Prefer audio devices: they are what changes, while keyboards and pointers stay paired.
	slices.SortStableFunc(reading.connected, func(a, b bluetoothDevice) int {
		if a.audio() == b.audio() {
			return 0
		}
		if a.audio() {
			return -1
		}
		return 1
	})
	return reading, nil
}

func (device bluetoothDevice) audio() bool {
	kind := strings.ToLower(device.kind)
	return strings.Contains(kind, "headset") || strings.Contains(kind, "headphone") ||
		strings.Contains(kind, "speaker") || strings.Contains(kind, "audio")
}

// labels returns the connected device's name, empty when the icon alone says enough.
func (reading bluetoothReading) labels() (string, string) {
	switch {
	case !reading.powered:
		return "", icons.BluetoothOff
	case len(reading.connected) == 0:
		return "", icons.Bluetooth
	}
	device := reading.connected[0]
	if device.audio() {
		return device.name, icons.Headphones
	}
	return device.name, icons.BluetoothConnected
}

// NativeMenu opens Apple's Bluetooth menu; macOS handles connecting and pairing.
func (item BluetoothItem) NativeMenu(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return openMenuExtra(ctx, item.command, "com.apple.menuextra.bluetooth", "bluetooth", "Bluetooth")
}
