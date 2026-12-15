package items

import (
	"context"
	"os"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

func wifiDetailsPopup() popupView {
	view := newPopup(wifiItemName, 7)
	view.keyWidth, view.valueWidth, view.align = 120, 240, sketchybar.PositionRight
	return view
}

func wifiDetailsAction(action string, _ int) (string, error) {
	if action == popupPageAction {
		return args.BuildCommand("wifi-details", action, "0")
	}
	return args.BuildCommand("wifi-details", action)
}

func (item WiFiItem) Details(ctx context.Context, bar sketchybar.API, action string) error {
	closeScript, err := wifiDetailsAction(popupCloseAction, 0)
	if err != nil {
		return err
	}
	return wifiDetailsPopup().load(ctx, bar, withPopupLock, popupLoadRequest{
		action: action, title: wifiTitle, closeScript: closeScript, requireHost: true,
	}, func(ctx context.Context) (Batches, error) {
		reading, queryErr := item.read(ctx)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if queryErr != nil {
			item.logger.WarnContext(ctx, "wifi: details unavailable", "operation", "connection_details", "device", reading.device, "error", queryErr)
		}
		hostname, _ := os.Hostname()
		return wifiDetailsPage(reading, hostname, queryErr)
	})
}

func wifiDetailsPage(reading wifiReading, hostname string, queryErr error) (Batches, error) {
	ssid := reading.ssid
	if ssid == "" && reading.state == wifiConnected {
		ssid = "Hidden by macOS"
	}
	entries := []popupEntry{
		{key: statusLabel, value: reading.state},
		{key: "Network", value: ssid},
		{key: "Interface", value: reading.device},
		{key: "IP", value: reading.address},
		{key: "Subnet mask", value: reading.mask},
		{key: "Router", value: reading.router},
		{key: "Hostname", value: hostname},
	}
	for index := range entries {
		if entries[index].value == "" {
			entries[index].value = unavailable
		}
	}
	message := ""
	if queryErr != nil {
		message = "Could not load Wi-Fi details — Refresh to retry"
	}
	return wifiDetailsPopup().page(popupPage{
		title: wifiTitle, message: message,
		header:  popupEntry{value: "Left-click the card to choose a network"},
		entries: entries, action: wifiDetailsAction,
	})
}
