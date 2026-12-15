//nolint:testpackage // Exercise parsing and emitted batches.
package items

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/lucax88x/wentsketchy/internal/textwidth"
	"github.com/stretchr/testify/require"
)

const batteryFixture = "Now drawing from 'AC Power'\n -InternalBattery-0 (id=123)\t100%; charged; 0:00 remaining present: true\n"

func TestUnitBatteryPercentage(t *testing.T) {
	for _, percent := range []int{0, 7, 50, 80, 100} {
		out := fmt.Sprintf("Now drawing from 'Battery Power'\n -InternalBattery-0 (id=123)\t%d%%; discharging; (no estimate)\n", percent)
		got, err := parseBatteryPercentage(out)
		require.NoError(t, err)
		require.Equal(t, percent, got)
	}
	for _, out := range []string{
		"", "Now drawing from 'AC Power'\n", "-InternalBattery-0 (id=1)\tNaN%; charged;",
		"-InternalBattery-0 (id=1)\t101%; charged;", "-InternalBattery-0 (id=1)\t-1%; charged;",
		"-InternalBattery-0 (id=1)\t0/0;", "unrelated 45%;",
	} {
		_, err := parseBatteryPercentage(out)
		require.Error(t, err, out)
	}
}

func TestUnitBatteryEventsAndRecovery(t *testing.T) {
	failed := false
	calls := 0
	item := NewBatteryItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		calls++
		require.Equal(t, "pmset", name)
		require.Equal(t, []string{"-g", "batt"}, argv)
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.InDelta(t, 3, time.Until(deadline).Seconds(), 0.1)
		if failed {
			return "", errors.New("pmset unavailable")
		}
		return batteryFixture, nil
	}))
	for _, event := range []string{events.Routine, events.Forced, events.PowerSourceChanged, events.SystemWoke, events.DisplayChange} {
		batches, err := item.Update(t.Context(), nil, "", &args.In{Name: batteryItemName, Event: event})
		require.NoError(t, err)
		require.Contains(t, widgetSettings(t, batches, batteryItemName), "label=100%")
		require.Contains(t, widgetSettings(t, batches, batteryDetailName), "label="+icons.Battery100)
		require.Contains(t, widgetSettings(t, batches, batteryDetailName), "label.color="+colors.Battery1)
	}
	for _, input := range []*args.In{{Name: "other", Event: events.Routine}, {Name: batteryItemName, Event: events.MouseClicked}} {
		batches, err := item.Update(t.Context(), nil, "", input)
		require.NoError(t, err)
		require.Empty(t, batches)
	}
	require.Equal(t, 5, calls)
	failed = true
	batches, err := item.Update(t.Context(), nil, "", &args.In{Name: batteryItemName, Event: events.Routine})
	require.NoError(t, err)
	require.Contains(t, widgetSettings(t, batches, batteryItemName), "label=N/A")
	require.Contains(t, widgetSettings(t, batches, batteryDetailName), "label="+icons.Battery100)
	require.Contains(t, widgetSettings(t, batches, batteryDetailName), "label.color="+settings.Sketchybar.IconColor)
	failed = false
	batches, err = item.Update(t.Context(), nil, "", &args.In{Name: batteryItemName, Event: events.SystemWoke})
	require.NoError(t, err)
	require.Contains(t, widgetSettings(t, batches, batteryItemName), "label=100%")
	require.Contains(t, widgetSettings(t, batches, batteryDetailName), "label.color="+colors.Battery1)
}

func TestUnitBatteryStackedLayout(t *testing.T) {
	item := NewBatteryItem(testutils.CreateTestLogger(), nil)
	for _, position := range []string{"left", "center", "right", "q", "e"} {
		t.Run(position, func(t *testing.T) {
			batches, err := item.Init(t.Context(), position, nil)
			require.NoError(t, err)
			percentage := widgetSettings(t, batches, batteryItemName)
			glyph := widgetSettings(t, batches, batteryDetailName)
			for _, row := range [][]string{percentage, glyph} {
				require.Contains(t, row, "icon.drawing=off")
				require.Contains(t, row, "label.align=center")
				require.Contains(t, row, "label.width=40")
				require.Contains(t, row, "label.padding_left=6")
				require.Contains(t, row, "label.padding_right=6")
				require.Contains(t, row, "background.drawing=off")
			}
			require.Contains(t, percentage, "label.font="+settings.Sketchybar.LabelFont+":Semibold:10.0")
			require.Contains(t, percentage, "label.y_offset=5")
			require.Contains(t, glyph, "label.font="+settings.Sketchybar.IconFont+":Regular:13.0")
			require.Contains(t, glyph, "label.y_offset=-6")
			require.Contains(t, glyph, "width=0")
			require.Contains(t, glyph, "updates=off")
			var order []string
			for _, row := range batches {
				if row[0] == "--add" {
					order = append(order, row[2])
				}
			}
			want := []string{batteryDetailName, batteryItemName, "battery.spacer", "battery.bracket"}
			if position == "right" || position == "q" {
				want = []string{"battery.spacer", batteryDetailName, batteryItemName, "battery.bracket"}
			}
			require.Equal(t, want, order)
			require.Contains(t, batches, []string{"--add", "bracket", "battery.bracket", batteryItemName})
			require.Contains(t, widgetSettings(t, batches, "battery.bracket"), "background.height=28")
			require.Contains(t, widgetSettings(t, batches, "battery.spacer"), "width=6")
			require.Contains(t, batches, []string{
				"--subscribe", batteryItemName, events.SystemWoke, events.PowerSourceChanged, events.DisplayChange,
			})
			require.NotContains(t, Flatten(batches...), "label=BATTERY")
		})
	}
}

func TestUnitBatteryStackedContentFits(t *testing.T) {
	for _, text := range []string{"0%", "100%", unavailable} {
		require.LessOrEqual(t, textwidth.Measure(text, settings.Sketchybar.LabelFont, "Semibold", 10), 28, text)
	}
	for _, glyph := range []string{icons.Battery0, icons.Battery25, icons.Battery50, icons.Battery75, icons.Battery100} {
		require.LessOrEqual(t, textwidth.Measure(glyph, settings.Sketchybar.IconFont, "Regular", 13), 28, glyph)
	}
}
