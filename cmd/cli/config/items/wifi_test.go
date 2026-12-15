//nolint:testpackage // Exercise macOS response parsing and fresh callback rendering.
package items

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

const wifiPortsFixture = `Hardware Port: Ethernet
Device: en0

Hardware Port: Wi-Fi
Device: en7
`

const wifiSummaryFixture = `<dictionary> {
  IPv4 : <array> {
    0 : <dictionary> {
      Addresses : <array> {
        0 : 192.0.2.10
      }
      Router : 192.0.2.1
      SubnetMasks : <array> {
        0 : 255.255.255.0
      }
    }
  }
  InterfaceType : WiFi
  LinkStatusActive : TRUE
  SSID : café "guest" $(ignored)
}`

func TestUnitWiFiParsing(t *testing.T) {
	for _, ports := range []string{wifiPortsFixture, "Hardware Port: AirPort\nDevice: en7\n"} {
		device, err := wifiDevice(ports)
		require.NoError(t, err)
		require.Equal(t, "en7", device)
	}
	for _, ports := range []string{"", "Hardware Port: Ethernet\nDevice: en0\n", "Hardware Port: Wi-Fi\n"} {
		_, err := wifiDevice(ports)
		require.Error(t, err)
	}
	reading, err := parseWiFiSummary("en7", wifiSummaryFixture)
	require.NoError(t, err)
	require.Equal(t, wifiReading{
		device: "en7", state: wifiConnected, ssid: `café "guest" $(ignored)`,
		address: "192.0.2.10", mask: "255.255.255.0", router: "192.0.2.1",
	}, reading)
	reading, err = parseWiFiSummary("en7", "LinkStatusActive : TRUE\nSSID : <redacted>\n")
	require.NoError(t, err)
	require.Equal(t, wifiConnected, reading.state)
	require.Empty(t, reading.ssid)
	require.Empty(t, reading.address, "associated networks need not have an IP address")
	reading, err = parseWiFiSummary("en7", "LinkStatusActive : FALSE\nSSID : stale network\n")
	require.NoError(t, err)
	require.Equal(t, wifiDisconnected, reading.state)
	require.Empty(t, reading.ssid)
	_, err = parseWiFiSummary("en7", "unrecognized response")
	require.Error(t, err)
	reading, err = parseWiFiSummary("en7", strings.ReplaceAll(wifiSummaryFixture, "192.0.2.10", "not an IP"))
	require.NoError(t, err)
	require.Empty(t, reading.address)
	require.Empty(t, wifiSummaryValue("Addresses : <array> {\n}\nOther : <array> {\n0 : 192.0.2.1\n}", "Addresses", true))
}

func wifiFixtureItem(t *testing.T, state *string) WiFiItem {
	t.Helper()
	item := NewWiFiItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		t.Helper()
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), collectionTimeout)
		if *state == "error" {
			return "", errors.New("collector failed")
		}
		switch argv[0] {
		case "-listallhardwareports":
			require.Equal(t, "/usr/sbin/networksetup", name)
			return wifiPortsFixture, nil
		case "-getairportpower":
			require.Equal(t, "en7", argv[1])
			if *state == "off" {
				return "Wi-Fi Power (en7): Off\n", nil
			}
			return "Wi-Fi Power (en7): On\n", nil
		case "getsummary":
			require.Equal(t, "/usr/sbin/ipconfig", name)
			require.Equal(t, "en7", argv[1])
			if *state == "redacted" || *state == "helper" {
				return "LinkStatusActive : TRUE\nSSID : <redacted>\n", nil
			}
			if *state == "disconnected" {
				return "LinkStatusActive : FALSE\n", nil
			}
			return wifiSummaryFixture, nil
		case "-n":
			require.Equal(t, "/usr/bin/open", name)
			require.Equal(t, "en7", argv[7])
			if *state == "helper" {
				require.NoError(t, os.WriteFile(argv[8], []byte(`{"ssid":"café guest","access":"authorized"}`), 0600))
				return "", nil
			}
			return "", errors.New("helper unavailable or permission denied")
		default:
			t.Fatalf("unexpected command: %s %v", name, argv)
			return "", nil
		}
	}))
	return fakeWiFiMeasurement(item)
}

func fakeWiFiMeasurement(item WiFiItem) WiFiItem {
	item.measureText = func(text, _, _ string, _ float64) int { return len([]rune(text)) * 5 }
	return item
}

func TestUnitWiFiCardFitsNetworkName(t *testing.T) {
	state := "helper"
	item := wifiFixtureItem(t, &state)
	item.measureText = func(text, _, _ string, _ float64) int {
		if text == "café guest" {
			return 90
		}
		return 24
	}
	for _, test := range []struct{ state, width string }{{"helper", "98"}, {"connected", "32"}} {
		state = test.state
		batches, err := item.Update(t.Context(), nil, "right", &args.In{Name: wifiItemName, Event: events.Routine})
		require.NoError(t, err)
		require.Contains(t, widgetSettings(t, batches, wifiItemName), "label.width="+test.width,
			"the single line must fit the network name and shrink after a shorter one")
	}
}

func TestUnitWiFiEventsAndRecovery(t *testing.T) {
	state := "connected"
	item := wifiFixtureItem(t, &state)
	for _, event := range []string{events.Routine, events.Forced, events.WifiChange, events.SystemWoke, events.DisplayChange} {
		batches, err := item.Update(t.Context(), nil, "right", &args.In{Name: wifiItemName, Event: event})
		require.NoError(t, err)
		require.Contains(t, widgetSettings(t, batches, wifiItemName), `label=café "guest" $(ignored)`)
		require.NotContains(t, Flatten(batches...), wifiDetailName, "the card has a single text line")
		require.NotContains(t, Flatten(batches...), "label=192.0.2.10", "IP addresses belong in the details popup")
	}
	for _, test := range []struct{ state, label, icon string }{
		{"error", "", icons.WiFiDisconnected},
		{"off", "", icons.WiFiDisconnected},
		{"disconnected", "", icons.WiFiDisconnected},
		{"redacted", "", icons.WiFi},
		{"helper", "café guest", icons.WiFi},
		{"connected", `café "guest" $(ignored)`, icons.WiFi},
	} {
		state = test.state
		batches, err := item.Update(t.Context(), nil, "right", &args.In{Name: wifiItemName, Event: events.WifiChange})
		require.NoError(t, err)
		require.Contains(t, widgetSettings(t, batches, wifiItemName), "label="+test.label)
		require.Contains(t, widgetSettings(t, batches, wifiItemName), "icon="+test.icon)
		drawing := "label.drawing=on"
		if test.label == "" {
			drawing = "label.drawing=off"
		}
		require.Contains(t, widgetSettings(t, batches, wifiItemName), drawing, "idle states show the icon alone")
	}
	for _, input := range []*args.In{
		{Name: wifiDetailName, Event: events.Routine}, {Name: wifiItemName, Event: events.MouseClicked},
	} {
		batches, err := item.Update(t.Context(), nil, "right", input)
		require.NoError(t, err)
		require.Empty(t, batches)
	}
}

func TestUnitWiFiDetailsMenu(t *testing.T) {
	state := "connected"
	item := wifiFixtureItem(t, &state)
	bar := &menuTestBar{itemsTestBar: &itemsTestBar{props: map[string]map[string]string{"wifi": {}}},
		bounds: map[string][]popupwatch.Rect{"wifi": {{X: 1200, Y: 0, Width: 60, Height: 32}}}}
	received := fakeMenuHelper(t, MenuScope(bar))
	require.NoError(t, item.NativeDetails(t.Context(), bar))
	menu := <-received
	require.Equal(t, wifiItemName, menu.Host)
	require.InDelta(t, 1200, menu.Anchor.X, 0)
	rows := func(entries []nativemenu.Item) string {
		var titles []string
		for _, entry := range entries {
			titles = append(titles, entry.Title)
		}
		return strings.Join(titles, "\n")
	}
	text := rows(menu.Items)
	require.Contains(t, text, `café "guest" $(ignored)`)
	require.Contains(t, text, "192.0.2.10")

	reading, err := item.read(t.Context())
	require.NoError(t, err)
	reading.ssid, reading.address = "", ""
	text = rows(wifiDetailItems(reading, "host", nil))
	require.Contains(t, text, "Hidden by macOS")
	require.Contains(t, text, unavailable, "a missing address shows as unavailable")
	require.Contains(t, rows(wifiDetailItems(reading, "host", errors.New("down"))), "Could not load Wi-Fi details")
}

func TestUnitWiFiNativeMenuCancellation(t *testing.T) {
	item := NewWiFiItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		require.Equal(t, "/usr/bin/osascript", name)
		require.Equal(t, "-e", argv[0])
		require.Contains(t, argv[1], "com.apple.menuextra.wifi")
		<-ctx.Done()
		return "", ctx.Err()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, item.NativeMenu(ctx), context.DeadlineExceeded)
}
