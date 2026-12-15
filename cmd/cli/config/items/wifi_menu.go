package items

import (
	"context"
	"os"
	"time"

	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// NativeMenu opens Apple's chooser; macOS handles joining networks and passwords.
func (item WiFiItem) NativeMenu(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return openMenuExtra(ctx, item.command, "com.apple.menuextra.wifi", "wifi", "Wi-Fi")
}

// NativeDetails shows the current connection as a native menu.
func (item WiFiItem) NativeDetails(ctx context.Context, bar sketchybar.API) error {
	reading, err := item.read(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		item.logger.WarnContext(ctx, "wifi: details unavailable", "operation", "connection_details", "device", reading.device, "error", err)
	}
	hostname, _ := os.Hostname()
	return showNativeMenu(ctx, bar, nativemenu.Menu{Host: wifiItemName, Items: wifiDetailItems(reading, hostname, err)},
		[]string{wifiItemName}, popupwatch.Sample)
}

func wifiDetailItems(reading wifiReading, hostname string, queryErr error) []nativemenu.Item {
	entries := []nativemenu.Item{{Title: wifiTitle, Header: true}}
	if queryErr != nil {
		entries = append(entries, nativemenu.Item{Title: "Could not load Wi-Fi details", Disabled: true})
	}
	ssid := reading.ssid
	if ssid == "" && reading.state == wifiConnected {
		ssid = "Hidden by macOS"
	}
	rows := [][2]string{
		{statusLabel, reading.state}, {"Network", ssid}, {"Interface", reading.device}, {"IP", reading.address},
		{"Subnet mask", reading.mask}, {"Router", reading.router}, {"Hostname", hostname},
	}
	for index := range rows {
		if rows[index][1] == "" {
			rows[index][1] = unavailable
		}
	}
	entries = append(entries, nativeDetailRows(rows)...)
	return append(entries, nativemenu.Item{Separator: true},
		nativemenu.Item{Title: "Left-click the card to choose a network", Disabled: true})
}
