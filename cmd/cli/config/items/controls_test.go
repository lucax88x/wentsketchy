//nolint:testpackage // Exercise the shared frame around the unexported card widgets.
package items

import (
	"slices"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/stretchr/testify/require"
)

func controlsFixture(t *testing.T) ControlsItem {
	t.Helper()
	wifiState, bluetooth, audio := "connected", bluetoothFixture, "50,false"
	return NewControlsItem(wifiFixtureItem(t, &wifiState), bluetoothFixtureItem(t, &bluetooth), audioFixtureItem(t, &audio))
}

func TestUnitControlsShareOneFrame(t *testing.T) {
	item := controlsFixture(t)
	for _, test := range []struct {
		position sketchybar.Position
		bracket  []string
	}{
		{sketchybar.PositionRight, s("--add", "bracket", "controls.bracket", audioItemName, bluetoothItemName, wifiItemName)},
		{sketchybar.PositionLeft, s("--add", "bracket", "controls.bracket", wifiItemName, bluetoothItemName, audioItemName)},
	} {
		batches, err := item.Init(t.Context(), test.position, nil)
		require.NoError(t, err)
		require.Contains(t, batches, test.bracket, "items are added in visual order for %s", test.position)
		brackets, spacers := 0, 0
		for _, row := range batches {
			if row[0] == "--add" && row[1] == "bracket" {
				brackets++
			}
			if row[0] == "--add" && strings.HasSuffix(row[2], ".spacer") {
				spacers++
				require.Equal(t, "controls.spacer", row[2])
			}
		}
		require.Equal(t, 1, brackets, "one frame around all three widgets")
		require.Equal(t, 1, spacers, "one gap after the shared frame")

		// Each member keeps its own items, callbacks and click actions.
		added := AddedItems(batches, test.position)
		for _, name := range []string{wifiItemName, wifiDetailName, bluetoothItemName, bluetoothDetailName,
			audioItemName, audioDetailName} {
			require.True(t, slices.Contains(added, name), name)
		}
		flat := strings.Join(Flatten(batches...), " ")
		for _, command := range []string{"wifi-menu", "bluetooth-menu", "audio-menu"} {
			require.Contains(t, flat, command)
		}
		require.Contains(t, batches, s("--subscribe", wifiItemName, events.WifiChange))
		require.Contains(t, batches, s("--subscribe", audioItemName, events.VolumeChange))
	}
}

func TestUnitControlsStandaloneFramesAreUnchanged(t *testing.T) {
	wifiState, bluetooth, audio := "connected", bluetoothFixture, "50,false"
	for name, widget := range map[string]cardWidget{
		wifiItemName: wifiFixtureItem(t, &wifiState), bluetoothItemName: bluetoothFixtureItem(t, &bluetooth),
		audioItemName: audioFixtureItem(t, &audio),
	} {
		batches, err := widget.Init(t.Context(), sketchybar.PositionRight, nil)
		require.NoError(t, err)
		require.Contains(t, batches, s("--add", "bracket", name+".bracket", name))
		require.Equal(t, s("--add", "item", name+".spacer", sketchybar.PositionRight), batches[0],
			"the right-side gap comes first")
	}
}

func TestUnitControlsRoutesEventsToTheirWidget(t *testing.T) {
	item := controlsFixture(t)
	for _, test := range []struct{ name, event string }{
		{wifiItemName, events.WifiChange}, {bluetoothItemName, events.Routine}, {audioItemName, events.VolumeChange},
	} {
		batches, err := item.Update(t.Context(), nil, sketchybar.PositionRight, &args.In{Name: test.name, Event: test.event})
		require.NoError(t, err)
		require.NotEmpty(t, batches, test.name)
		for _, row := range batches {
			require.Equal(t, test.name, row[1], "only %s is updated", test.name)
		}
	}
	batches, err := item.Update(t.Context(), nil, sketchybar.PositionRight, &args.In{Name: "cpu", Event: events.Routine})
	require.NoError(t, err)
	require.Empty(t, batches)
}
