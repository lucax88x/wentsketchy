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

func TestUnitWiFiDetailsFreshCallbacks(t *testing.T) {
	state := "connected"
	bar := &processPopupBar{props: map[string]map[string]string{"wifi": {}, "wifi.dismiss": {}}}
	callback := func(action string) {
		t.Helper()
		require.NoError(t, wifiFixtureItem(t, &state).Details(t.Context(), bar, action))
	}
	callback("toggle")
	require.Equal(t, "on", bar.props["wifi"]["popup.drawing"])
	require.Equal(t, `café "guest" $(ignored)`, bar.props["wifi.row.1"]["label"])
	require.Equal(t, "192.0.2.10", bar.props["wifi.row.3"]["label"])
	count := len(bar.props)
	state = "redacted"
	callback("page")
	require.Len(t, bar.props, count)
	require.Equal(t, "Hidden by macOS", bar.props["wifi.row.1"]["label"])
	require.Equal(t, unavailable, bar.props["wifi.row.3"]["label"], "stale addresses must be cleared")
	state = "error"
	callback("page")
	require.Contains(t, bar.props["wifi.header"]["label"], "Could not load")
	require.Equal(t, "off", bar.props["wifi.row.0"]["drawing"])
	state = "connected"
	callback("page")
	require.Equal(t, "on", bar.props["wifi.row.0"]["drawing"])
	callback("close")
	require.Equal(t, "off", bar.props["wifi"]["popup.drawing"])
	delete(bar.props, "wifi")
	callback("toggle")
	require.NotContains(t, bar.props, "wifi", "stale callbacks must not recreate a removed widget")
}

func TestUnitWiFiNativeMenuCancellation(t *testing.T) {
	bar := &processPopupBar{props: map[string]map[string]string{"wifi": {}, "wifi.body": {}, "wifi.dismiss": {}}}
	item := NewWiFiItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		require.Equal(t, "/usr/bin/osascript", name)
		require.Equal(t, "-e", argv[0])
		require.Contains(t, argv[1], "com.apple.menuextra.wifi")
		require.Equal(t, "off", bar.props["wifi"]["popup.drawing"])
		<-ctx.Done()
		return "", ctx.Err()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, item.NativeMenu(ctx, bar), context.DeadlineExceeded)
}
