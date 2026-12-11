package items

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/lucax88x/wentsketchy/internal/logging"
)

const wifiConnected = "Connected"
const wifiDisconnected = "Disconnected"
const wifiOff = "Wi-Fi Off"
const wifiTitle = "Wi-Fi"

type wifiReading struct {
	device, state, ssid   string
	address, mask, router string
}

// Each callback discovers the interface afresh; Wi-Fi is not always en0.
func (item WiFiItem) read(ctx context.Context) (wifiReading, error) {
	ctx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	ports, err := item.command.Run(ctx, "/usr/sbin/networksetup", "-listallhardwareports")
	if err != nil {
		return wifiReading{}, fmt.Errorf("wifi: discover interface: %w", err)
	}
	device, err := wifiDevice(ports)
	if err != nil {
		return wifiReading{}, err
	}
	reading := wifiReading{device: device}
	power, err := item.command.Run(ctx, "/usr/sbin/networksetup", "-getairportpower", device)
	if err != nil {
		return reading, fmt.Errorf("wifi: read power: %w", err)
	}
	switch {
	case strings.HasSuffix(strings.TrimSpace(power), ": Off"):
		reading.state = wifiOff
		return reading, nil
	case !strings.HasSuffix(strings.TrimSpace(power), ": On"):
		return reading, fmt.Errorf("wifi: unrecognized power response: device=%s output=%q", device, logging.Excerpt(power))
	}
	summary, err := item.command.Run(ctx, "/usr/sbin/ipconfig", "getsummary", device)
	if err != nil {
		return reading, fmt.Errorf("wifi: read connection: %w", err)
	}
	reading, err = parseWiFiSummary(device, summary)
	if err == nil && reading.state == wifiConnected && reading.ssid == "" {
		reading.ssid = item.readNetworkName(ctx, device)
	}
	return reading, err
}

func wifiDevice(ports string) (string, error) {
	wifi := false
	for line := range strings.SplitSeq(ports, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), ": ")
		if !found {
			continue
		}
		switch key {
		case "Hardware Port":
			wifi = value == wifiTitle || value == "AirPort"
		case "Device":
			if wifi && value != "" {
				return value, nil
			}
		}
	}
	return "", errors.New("wifi: no Wi-Fi hardware interface found")
}

func parseWiFiSummary(device, summary string) (wifiReading, error) {
	reading := wifiReading{device: device, state: wifiDisconnected}
	switch wifiSummaryValue(summary, "LinkStatusActive", false) {
	case "FALSE":
		return reading, nil
	case "TRUE":
		reading.state = wifiConnected
	default:
		return reading, fmt.Errorf("wifi: connection status unavailable: device=%s LinkStatusActive=%q",
			device, wifiSummaryValue(summary, "LinkStatusActive", false))
	}
	reading.ssid = wifiSummaryValue(summary, "SSID", false)
	if reading.ssid == "<redacted>" {
		reading.ssid = ""
	}
	// IP information can be absent for an associated network without a DHCP lease.
	reading.address = wifiSummaryIP(summary, "Addresses", true)
	reading.mask = wifiSummaryIP(summary, "SubnetMasks", true)
	reading.router = wifiSummaryIP(summary, "Router", false)
	return reading, nil
}

func wifiSummaryIP(summary, key string, array bool) string {
	value := wifiSummaryValue(summary, key, array)
	if net.ParseIP(value) == nil {
		return ""
	}
	return value
}

func wifiSummaryValue(summary, key string, array bool) string {
	arrayEntry := false
	for line := range strings.SplitSeq(summary, "\n") {
		if arrayEntry && strings.TrimSpace(line) == "}" {
			return ""
		}
		name, value, found := strings.Cut(strings.TrimSpace(line), " : ")
		if !found {
			continue
		}
		if name == key {
			if !array {
				return value
			}
			// ipconfig prints array entries as "0 : value" on the following line.
			if value != "<array> {" {
				return ""
			}
			key, array, arrayEntry = "0", false, true
		}
	}
	return ""
}
