//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/clock"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegrationWidgetSpacingAcrossPositions(t *testing.T) {
	testutils.RequireNativeSession(t)
	for _, position := range []string{"left", "center", "right", "q", "e"} {
		t.Run(position, func(t *testing.T) {
			ctx, native := isolatedHerdrBar(t)
			executable, err := os.Executable()
			require.NoError(t, err)
			bar := callbackBar{namedHerdrBar: native, testExecutable: executable, callback: "/usr/bin/true"}
			logger := testutils.CreateTestLogger()
			data := &groupAerospace{tree: groupTree([]int{42}, nil), focused: "1"}
			spaces := items.NewAerospaceItem(logger, data, bar)
			agents := items.NewHerdrItem(&agentCore{}, bar, 1)
			widgets := []items.WentsketchyItem{
				items.NewMainIconItem(), spaces, agents, items.NewFrontAppItem(),
				items.NewSensorsItem(logger, nil), items.NewCPUItem(logger, nil), items.NewBatteryItem(logger, nil),
				items.NewDateItem(clock.NewSystemCock()),
			}
			batches, err := items.Defaults(nil)
			require.NoError(t, err)
			for _, widget := range widgets {
				batches, err = widget.Init(ctx, position, batches)
				require.NoError(t, err)
			}
			batches = append(batches, []string{"--set", "front_app", "label=App"})
			// Exercise two batches of frames so the fixture also fits beside a laptop notch.
			metricNames := []string{"sensors.temperatures", "sensors.fans", "sensors.bracket", "sensors.spacer",
				"cpu.percent", "cpu.top", "cpu.user", "cpu.sys", "cpu.bracket", "cpu.spacer",
				"battery", "battery.detail", "battery.bracket", "battery.spacer", "date"}
			for _, name := range metricNames {
				batches = append(batches, []string{"--set", name, "drawing=off"})
			}
			require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
			require.NoError(t, bar.Run(ctx, []string{"--bar", "drawing=on"}))
			require.NoError(t, agents.Render(ctx, []herdr.Agent{
				{Address: "a", Status: "working"}, {Address: "b", Status: "working"}, {Address: "c", Status: "idle"},
			}, true))
			frames := []string{"main_icon", "aerospace.bracket.1", "aerospace.workspace.2", "aerospace.help",
				agentItemName("a"), "herdr.group.idle", "herdr.overflow", "front_app"}
			requireWidgetGaps(ctx, t, native, frames)
			// Collapse an expanded workspace and all agent pills, then regrow them.
			data.focused = "2"
			batches, err = spaces.CheckTree(ctx, nil)
			require.NoError(t, err)
			require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
			require.NoError(t, agents.Render(ctx, nil, true))
			frames[1] = "aerospace.workspace.1"
			frames = slices.Delete(frames, 4, 7)
			frames = append(frames, "herdr")
			requireWidgetGaps(ctx, t, native, frames)
			require.NoError(t, agents.Render(ctx, []herdr.Agent{{Address: "a", Status: "working"}}, true))
			frames[len(frames)-1] = agentItemName("a")
			requireWidgetGaps(ctx, t, native, frames)
			inventory, err := bar.QueryBar(ctx)
			require.NoError(t, err)
			batches = nil
			for _, name := range inventory.Items {
				if name == "main_icon" || name == "front_app" || strings.HasPrefix(name, "aerospace.") ||
					name == "herdr" || strings.HasPrefix(name, "herdr.") {
					batches = append(batches, []string{"--set", name, "drawing=off"})
				}
			}
			for _, name := range metricNames {
				batches = append(batches, []string{"--set", name, "drawing=on"})
			}
			require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
			requireWidgetGaps(ctx, t, native, []string{"sensors.bracket", "cpu.bracket", "battery.bracket", "date"})
			requireBatteryStackGeometry(ctx, t, native)
		})
	}
}

func requireBatteryStackGeometry(ctx context.Context, t *testing.T, bar namedHerdrBar) {
	t.Helper()
	for _, label := range []string{"0%", "100%", "N/A"} {
		require.NoError(t, bar.Run(ctx, []string{"--set", "battery", "updates=off", "script=", "label=" + label}))
		percentage := readNativeItem(ctx, t, bar, "battery")
		glyph := readNativeItem(ctx, t, bar, "battery.detail")
		frame := readNativeItem(ctx, t, bar, "battery.bracket")
		require.Equal(t, label, percentage.Label.Value)
		require.Equal(t, settings.Sketchybar.LabelFont+":Semibold:10.00", percentage.Label.Font)
		require.Equal(t, settings.Sketchybar.IconFont+":Regular:13.00", glyph.Label.Font)
		require.NotEmpty(t, percentage.Bounds)
		for display, bounds := range percentage.Bounds {
			if bounds.Size[0] <= 1 {
				continue
			}
			require.InDelta(t, 40, bounds.Size[0], .01, label)
			require.InDelta(t, 40, frame.Bounds[display].Size[0], .01, label)
			require.InDelta(t, bounds.Origin[0], glyph.Bounds[display].Origin[0], .01, "rows must share an anchor")
		}
	}
}

func requireWidgetGaps(ctx context.Context, t *testing.T, bar namedHerdrBar, names []string) {
	t.Helper()
	type frame struct {
		name     string
		x, width float64
	}
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		byDisplay := make(map[string][]frame)
		for _, name := range names {
			row := readNativeItem(ctx, t, bar, name)
			for display, bounds := range row.Bounds {
				if bounds.Size[0] > 1 {
					byDisplay[display] = append(byDisplay[display], frame{name, bounds.Origin[0], bounds.Size[0]})
				}
			}
		}
		require.NotEmpty(collect, byDisplay)
		for display, frames := range byDisplay {
			slices.SortFunc(frames, func(a, b frame) int {
				if a.x < b.x {
					return -1
				}
				return 1
			})
			for index := 1; index < len(frames); index++ {
				gap := frames[index].x - frames[index-1].x - frames[index-1].width
				require.InDelta(collect, *settings.Sketchybar.ItemSpacing, gap, .01,
					"%s: %s → %s", display, frames[index-1].name, frames[index].name)
			}
		}
	}, 3*time.Second, 25*time.Millisecond)
}
