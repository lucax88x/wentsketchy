//nolint:testpackage // Exercise injected collectors without external programs.
package items

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type widgetRunnerFunc func(context.Context, string, ...string) (string, error)

func (fn widgetRunnerFunc) Run(ctx context.Context, name string, argv ...string) (string, error) {
	return fn(ctx, name, argv...)
}

func widgetSettings(t *testing.T, batches Batches, name string) []string {
	t.Helper()
	for _, row := range batches {
		if len(row) >= 2 && row[0] == "--set" && row[1] == name {
			return row[2:]
		}
	}
	t.Fatalf("missing settings for %s", name)
	return nil
}

func TestUnitCollectionCancellation(t *testing.T) {
	logger := testutils.CreateTestLogger()
	runner := widgetRunnerFunc(func(ctx context.Context, _ string, _ ...string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	})
	for _, tc := range []struct {
		name string
		item WentsketchyItem
	}{
		{batteryItemName, NewBatteryItem(logger, runner)},
		{wifiItemName, fakeWiFiMeasurement(NewWiFiItem(logger, runner))},
		{bluetoothItemName, fakeBluetoothMeasurement(NewBluetoothItem(logger, runner))},
		{cpuItemPercentName, NewCPUItem(logger, runner)},
		{sensorsItemFansName, NewSensorsItem(logger, runner)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
			defer cancel()
			start := time.Now()
			batches, err := tc.item.Update(ctx, nil, "", &args.In{Name: tc.name, Event: "routine"})
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.Empty(t, batches)
			require.Less(t, time.Since(start), time.Second)
		})
	}
}

func TestUnitCollectorInitialization(t *testing.T) {
	logger := testutils.CreateTestLogger()
	runner := widgetRunnerFunc(func(_ context.Context, _ string, _ ...string) (string, error) {
		t.Fatal("initialization must not collect readings")
		return "", nil
	})
	for _, tc := range []struct {
		name      string
		item      WentsketchyItem
		order     []string
		frequency string
	}{
		{batteryItemName, NewBatteryItem(logger, runner), []string{
			"battery.spacer", "battery.detail", batteryItemName, "battery.bracket",
		}, "update_freq=120"},
		{wifiItemName, fakeWiFiMeasurement(NewWiFiItem(logger, runner)), []string{
			"wifi.spacer", wifiDetailName, wifiItemName, "wifi.bracket",
		}, "update_freq=30"},
		{bluetoothItemName, fakeBluetoothMeasurement(NewBluetoothItem(logger, runner)), []string{
			"bluetooth.spacer", bluetoothDetailName, bluetoothItemName, "bluetooth.bracket",
		}, "update_freq=10"},
		{cpuItemPercentName, NewCPUItem(logger, runner), []string{
			cpuItemSpacerName, cpuItemUserName, cpuItemSysName, cpuItemTopName, cpuItemPercentName, cpuBracketName,
		}, "update_freq=4"},
		{sensorsItemFansName, NewSensorsItem(logger, runner), []string{
			sensorsItemSpacerName, sensorsItemFansName, sensorsItemTemperaturesName, sensorsBracketName,
		}, "update_freq=4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			batches, err := tc.item.Init(t.Context(), "right", nil)
			require.NoError(t, err)
			require.Contains(t, widgetSettings(t, batches, tc.name), tc.frequency)
			var order []string
			for _, row := range batches {
				if row[0] == "--add" && !strings.HasPrefix(row[3], "popup.") {
					order = append(order, row[2])
				}
			}
			require.Equal(t, tc.order, order)
			require.Equal(t, []string{tc.name}, subscribers(batches, "system_woke"))
			require.Equal(t, []string{tc.name}, subscribers(batches, "display_change"))
			reloaded, err := tc.item.Init(t.Context(), "right", nil)
			require.NoError(t, err)
			require.Equal(t, batches, reloaded)
		})
	}
}

func subscribers(batches Batches, event string) []string {
	var names []string
	for _, row := range batches {
		if row[0] == "--subscribe" && slices.Contains(row[2:], event) {
			names = append(names, row[1])
		}
	}
	return names
}
