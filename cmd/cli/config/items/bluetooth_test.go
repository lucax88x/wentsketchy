//nolint:testpackage // Exercise system_profiler parsing and fresh callback rendering.
package items

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

const bluetoothFixture = `{
  "SPBluetoothDataType" : [{
    "controller_properties" : {"controller_state" : "attrib_on"},
    "device_connected" : [
      {"Magic Keyboard" : {"device_minorType" : "Keyboard"}},
      {"MOMENTUM 4" : {"device_minorType" : "Headset"}}
    ],
    "device_not_connected" : [{"Magic Trackpad" : {"device_minorType" : "Magic Trackpad"}}]
  }]
}`

const bluetoothIdleFixture = `{"SPBluetoothDataType":[{"controller_properties":{"controller_state":"attrib_on"}}]}`
const bluetoothOffFixture = `{"SPBluetoothDataType":[{"controller_properties":{"controller_state":"attrib_off"}}]}`

func TestUnitBluetoothParsing(t *testing.T) {
	reading, err := parseBluetooth(bluetoothFixture)
	require.NoError(t, err)
	require.Equal(t, bluetoothReading{powered: true, connected: []bluetoothDevice{
		{name: "MOMENTUM 4", kind: "Headset"}, {name: "Magic Keyboard", kind: "Keyboard"},
	}}, reading, "audio devices come first")
	reading, err = parseBluetooth(bluetoothIdleFixture)
	require.NoError(t, err)
	require.Equal(t, bluetoothReading{powered: true}, reading)
	reading, err = parseBluetooth(bluetoothOffFixture)
	require.NoError(t, err)
	require.False(t, reading.powered)
	for _, output := range []string{"", "not json", `{"SPBluetoothDataType":[]}`,
		`{"SPBluetoothDataType":[{"controller_properties":{"controller_state":"other"}}]}`} {
		_, err = parseBluetooth(output)
		require.Error(t, err, output)
	}
}

func bluetoothFixtureItem(t *testing.T, output *string) BluetoothItem {
	t.Helper()
	item := NewBluetoothItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), collectionTimeout)
		require.Equal(t, "/usr/sbin/system_profiler", name)
		require.Equal(t, []string{"SPBluetoothDataType", "-json", "-detailLevel", "mini"}, argv)
		if *output == "error" {
			return "", errors.New("collector failed")
		}
		return *output, nil
	}))
	return fakeBluetoothMeasurement(item)
}

func fakeBluetoothMeasurement(item BluetoothItem) BluetoothItem {
	item.measureText = func(text, _, _ string, _ float64) int { return len([]rune(text)) * 5 }
	return item
}

func TestUnitBluetoothEventsAndRecovery(t *testing.T) {
	output := bluetoothFixture
	item := bluetoothFixtureItem(t, &output)
	for _, test := range []struct{ output, label, icon string }{
		{bluetoothFixture, "MOMENTUM 4", icons.Headphones},
		{`{"SPBluetoothDataType":[{"controller_properties":{"controller_state":"attrib_on"},
			"device_connected":[{"Magic Mouse":{"device_minorType":"Mouse"}}]}]}`,
			"Magic Mouse", icons.BluetoothConnected},
		{bluetoothIdleFixture, "", icons.Bluetooth},
		{bluetoothOffFixture, "", icons.BluetoothOff},
		{"error", "", icons.BluetoothOff},
		{bluetoothFixture, "MOMENTUM 4", icons.Headphones},
	} {
		output = test.output
		for _, event := range []string{events.Routine, events.Forced, events.SystemWoke, events.DisplayChange} {
			batches, err := item.Update(t.Context(), nil, "right", &args.In{Name: bluetoothItemName, Event: event})
			require.NoError(t, err)
			settings := widgetSettings(t, batches, bluetoothItemName)
			require.Contains(t, settings, "label="+test.label)
			require.Contains(t, settings, "icon="+test.icon)
			if test.label == "" {
				require.Contains(t, settings, "label.drawing=off", "the icon alone must carry idle states")
			} else {
				require.Contains(t, settings, "label.drawing=on")
				require.Contains(t, settings, "label.width="+strconv.Itoa(len([]rune(test.label))*5+8))
			}
			require.NotContains(t, Flatten(batches...), bluetoothDetailName, "the card has a single text line")
		}
	}
	for _, input := range []*args.In{
		{Name: bluetoothDetailName, Event: events.Routine}, {Name: bluetoothItemName, Event: events.MouseClicked},
	} {
		batches, err := item.Update(t.Context(), nil, "right", input)
		require.NoError(t, err)
		require.Empty(t, batches)
	}
}

func TestUnitBluetoothClickOpensNativeMenu(t *testing.T) {
	output := bluetoothFixture
	batches, err := bluetoothFixtureItem(t, &output).Init(t.Context(), "right", nil)
	require.NoError(t, err)
	for _, name := range []string{bluetoothItemName, bluetoothDetailName} {
		var settings []string
		for _, row := range batches {
			if row[0] == "--set" && row[1] == name {
				settings = row[2:]
			}
		}
		require.Contains(t, settings, "label.drawing=off", "the card starts icon-only")
		require.Contains(t, strings.Join(settings, " "), "click_script=")
		require.Contains(t, strings.Join(settings, " "), "bluetooth-menu")
	}
}

func TestUnitBluetoothNativeMenuCancellation(t *testing.T) {
	item := NewBluetoothItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		require.Equal(t, "/usr/bin/osascript", name)
		require.Equal(t, "-e", argv[0])
		require.Contains(t, argv[1], `"com.apple.menuextra.bluetooth"`)
		<-ctx.Done()
		return "", ctx.Err()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, item.NativeMenu(ctx), context.DeadlineExceeded)
}
