//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type popupNativeRow struct {
	Geometry struct {
		Drawing    string `json:"drawing"`
		YOffset    int    `json:"y_offset"`
		Width      int    `json:"width"`
		Background struct {
			Drawing string `json:"drawing"`
		} `json:"background"`
	} `json:"geometry"`
	Popup struct {
		Background struct {
			BorderWidth  int    `json:"border_width"`
			CornerRadius int    `json:"corner_radius"`
			Color        string `json:"color"`
		} `json:"background"`
	} `json:"popup"`
	Icon struct {
		Value string `json:"value"`
		Font  string `json:"font"`
	} `json:"icon"`
	Label struct {
		Drawing string `json:"drawing"`
		Value   string `json:"value"`
		Font    string `json:"font"`
	} `json:"label"`
	Bounds map[string]struct {
		Origin [2]float64 `json:"origin"`
		Size   [2]float64 `json:"size"`
	} `json:"bounding_rects"`
}

func readPopupRow(ctx context.Context, t *testing.T, bar namedHerdrBar, name string) popupNativeRow {
	t.Helper()
	out, err := bar.output(ctx, "--query", name)
	require.NoError(t, err)
	var row popupNativeRow
	require.NoError(t, json.Unmarshal(out, &row))
	return row
}

func requirePopupFooter(
	t *testing.T, display string, contentBottom float64, origin, size [2]float64, y, right map[string]float64,
) {
	t.Helper()
	require.InDelta(t, 32, size[0], .01)
	origin[1] += size[1] - 24 // Content overlays the upper part of each action window.
	if previousY, exists := y[display]; exists {
		require.InDelta(t, previousY, origin[1], .01, "footer controls must share a row")
		require.InDelta(t, right[display], origin[0], .01, "footer targets must not overlap")
	} else {
		require.InDelta(t, contentBottom, origin[1], .01, "footer must immediately follow content without a seam")
	}
	y[display], right[display] = origin[1], origin[0]+size[0]
}

func requirePopupMenuGeometry(ctx context.Context, t *testing.T, bar namedHerdrBar, host string) {
	t.Helper()
	inventory, err := bar.QueryBar(ctx)
	require.NoError(t, err)
	bottoms, widths := make(map[string]float64), make(map[string]float64)
	footerY, footerRight := make(map[string]float64), make(map[string]float64)
	visibleRows := 0
	for _, name := range inventory.Items {
		if !strings.HasPrefix(name, host+".") {
			continue
		}
		suffix := strings.TrimPrefix(name, host+".")
		if !slices.Contains([]string{"title", "header", "previous", "next", "refresh", "close"}, suffix) &&
			!strings.HasPrefix(suffix, "row.") {
			continue
		}
		row := readPopupRow(ctx, t, bar, name)
		if row.Geometry.Drawing != "on" {
			continue
		}
		visibleRows++
		require.NotEmpty(t, row.Bounds, name)
		for display, bounds := range row.Bounds {
			if bounds.Size[0] <= 1 {
				continue // SketchyBar reports a placeholder on inactive displays.
			}
			if slices.Contains([]string{"previous", "next", "refresh", "close"}, suffix) {
				require.InDelta(t, -(bounds.Size[1]-24)/2, float64(row.Geometry.YOffset), .01)
				requirePopupFooter(t, display, bottoms[display], bounds.Origin, bounds.Size, footerY, footerRight)
				continue
			}
			require.InDelta(t, 24, bounds.Size[1], .01, name)
			require.Equal(t, "off", row.Geometry.Background.Drawing, "content rows must not draw separate panels")
			if bottom, exists := bottoms[display]; exists {
				require.InDelta(t, bottom, bounds.Origin[1], .01, name)
				require.InDelta(t, widths[display], bounds.Size[0], .01, name)
			}
			bottoms[display] = bounds.Origin[1] + bounds.Size[1]
			widths[display] = bounds.Size[0]
		}
	}
	require.Positive(t, visibleRows)
	require.NotEmpty(t, widths, "popup must have a real layout on an active display")
	require.NotEmpty(t, footerY, "popup must have a horizontal footer")
	requirePopupFrame(ctx, t, bar, host)
}

func requirePopupFrame(ctx context.Context, t *testing.T, bar namedHerdrBar, host string) {
	t.Helper()
	frame := readPopupRow(ctx, t, bar, host)
	body := readPopupRow(ctx, t, bar, host+".body")
	require.Equal(t, *settings.Sketchybar.ItemBorderWidth, frame.Popup.Background.BorderWidth)
	require.Equal(t, *settings.Sketchybar.ItemRadius, frame.Popup.Background.CornerRadius)
	require.Zero(t, body.Popup.Background.BorderWidth, "only the outer frame may have a border")
	require.Equal(t, "0x0", body.Popup.Background.Color)
	// Herdr animates the host's width; let its anchor settle before comparing
	// independently queried native windows.
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		title := readPopupRow(ctx, t, bar, host+".title")
		right := readPopupRow(ctx, t, bar, host+".footer.right")
		currentBody := readPopupRow(ctx, t, bar, host+".body")
		for display, bounds := range title.Bounds {
			if bounds.Size[0] <= 1 {
				continue
			}
			edge := right.Bounds[display]
			require.InDelta(collect, bounds.Origin[0]+bounds.Size[0], edge.Origin[0]+edge.Size[0], .01,
				"footer and content must have matching right edges")
			require.InDelta(collect, bounds.Origin[0], currentBody.Bounds[display].Origin[0], .01,
				"footer and content must have matching left edges")
		}
	}, time.Second, 20*time.Millisecond)
}

func TestIntegrationSharedPopupPresentation(t *testing.T) {
	testutils.RequireNativeSession(t)
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	for _, geometry := range [][2]int{{1, 9}, {3, 12}, {0, 0}} {
		settings.Sketchybar.ItemBorderWidth, settings.Sketchybar.ItemRadius = &geometry[0], &geometry[1]
		for _, position := range []string{"top", "bottom"} {
			t.Run(fmt.Sprintf("width=%d/radius=%d/%s", geometry[0], geometry[1], position),
				func(t *testing.T) { testSharedPopupPresentation(t, position) })
		}
	}
}

func testSharedPopupPresentation(t *testing.T, position string) {
	t.Helper()
	ctx, native := isolatedHerdrBar(t)
	executable, err := os.Executable()
	require.NoError(t, err)
	// Presentation fixtures never launch the test binary as a widget callback.
	bar := popupCallbackBar{namedHerdrBar: native, testExecutable: executable, callback: "/usr/bin/true"}
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	bindings := &helpAerospace{bindings: []aerospace.Binding{{Shortcut: "alt-a", Mode: "main", Command: "focus left"}}}
	help := items.NewAerospaceItem(testutils.CreateTestLogger(), bindings, bar)
	batches, err = help.Init(ctx, "left", batches)
	require.NoError(t, err)
	cpu := items.NewCPUItem(testutils.CreateTestLogger(), command.NewCommand(testutils.CreateTestLogger()))
	batches, err = cpu.Init(ctx, "right", batches)
	require.NoError(t, err)
	batches = append(batches, []string{"--set", "cpu.percent", "updates=off", "script="})
	core := &agentCore{agents: []herdr.Agent{{Address: "test", Status: "idle"}},
		terminal: herdr.Terminal{Address: "test", State: "live", Status: &herdr.Status{App: "codex", State: "idle"}}}
	agents := items.NewHerdrItem(core, bar, 1)
	batches, err = agents.Init(ctx, "left", batches)
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	require.NoError(t, bar.Run(ctx, []string{"--bar", "drawing=on", "position=" + position}))
	require.NoError(t, help.Help(ctx, "toggle", 0))
	requirePopupMenuGeometry(ctx, t, native, "aerospace.help")
	closeRow := readPopupRow(ctx, t, native, "aerospace.help.close")
	require.Equal(t, icons.Close, closeRow.Icon.Value)
	require.Equal(t, "off", closeRow.Label.Drawing)
	require.Contains(t, closeRow.Icon.Font, "14.00")
	require.NoError(t, help.Help(ctx, "close", 0))
	require.NoError(t, cpu.Processes(ctx, bar, "toggle", 0))
	requirePopupMenuGeometry(ctx, t, native, "cpu.percent")
	process := readPopupRow(ctx, t, native, "cpu.percent.row.0")
	require.Contains(t, process.Icon.Font, "SF Mono:Regular:11.00")
	require.NoError(t, cpu.Processes(ctx, bar, "page", 1))
	requirePopupMenuGeometry(ctx, t, native, "cpu.percent")
	require.NoError(t, cpu.Processes(ctx, bar, "page", 999999))
	requirePopupMenuGeometry(ctx, t, native, "cpu.percent")
	require.NoError(t, cpu.Processes(ctx, bar, "close", 0))
	require.NoError(t, agents.Render(ctx, core.agents, true))
	require.NoError(t, agents.Popup(ctx, "toggle-group", "idle"))
	requirePopupMenuGeometry(ctx, t, native, "herdr.group.idle")
	require.NoError(t, agents.Popup(ctx, "group-details", "idle:test"))
	requirePopupMenuGeometry(ctx, t, native, "herdr.group.idle")
	back := readPopupRow(ctx, t, native, "herdr.group.idle.previous")
	require.Equal(t, icons.Back, back.Icon.Value)
	require.Equal(t, "off", back.Label.Drawing)
	require.NoError(t, agents.Render(ctx, nil, true))
	visible, err := bar.PopupVisible(ctx, "herdr.group.idle")
	require.NoError(t, err)
	require.False(t, visible)
	require.NoError(t, agents.Render(ctx, []herdr.Agent{{Address: "test", Status: "working"}}, true))
	host := agentItemName("test")
	require.Eventually(t, func() bool { return readPopupRow(ctx, t, native, host).Geometry.Width == 28 },
		time.Second, 20*time.Millisecond)
	require.NoError(t, agents.Popup(ctx, "toggle", "test"))
	requirePopupMenuGeometry(ctx, t, native, host)
	require.NoError(t, agents.Render(ctx, nil, true))
	inventory, err := bar.QueryBar(ctx)
	require.NoError(t, err)
	for _, name := range inventory.Items {
		require.False(t, name == host || strings.HasPrefix(name, host+"."), "removed agent must leave no popup items")
	}
}
