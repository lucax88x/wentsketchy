//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type herdrNativeItem struct {
	Geometry struct {
		Drawing  string `json:"drawing"`
		Position string `json:"position"`
	} `json:"geometry"`
	Bounds map[string]struct {
		Origin [2]float64 `json:"origin"`
		Size   [2]float64 `json:"size"`
	} `json:"bounding_rects"`
}

func requireHerdrCoordinates(ctx context.Context, t *testing.T, bar namedHerdrBar, position string, names []string) {
	t.Helper()
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		previous := make(map[string]float64)
		for _, name := range names {
			out, err := bar.output(ctx, "--query", name)
			require.NoError(collect, err)
			var item herdrNativeItem
			require.NoError(collect, json.Unmarshal(out, &item))
			require.Equal(collect, position, item.Geometry.Position)
			require.Equal(collect, "on", item.Geometry.Drawing)
			require.NotEmpty(collect, item.Bounds)
			for display, bounds := range item.Bounds {
				require.Positive(collect, bounds.Size[0], "%s on %s", name, display)
				if x, exists := previous[display]; exists {
					require.Greater(collect, bounds.Origin[0], x, "%s on %s", name, display)
				}
				previous[display] = bounds.Origin[0]
			}
		}
	}, 2*time.Second, 25*time.Millisecond)
}

func TestIntegrationHerdrPhysicalOrderAcrossPositions(t *testing.T) {
	testutils.RequireNativeSession(t)
	for _, position := range []sketchybar.Position{
		sketchybar.PositionLeft, sketchybar.PositionCenter, sketchybar.PositionRight,
		sketchybar.PositionLeftNotch, sketchybar.PositionRightNotch,
	} {
		t.Run(position, func(t *testing.T) {
			ctx, bar := isolatedHerdrBar(t)
			item := items.NewHerdrItem(&agentCore{}, bar, 3)
			batches, err := items.Defaults(nil)
			require.NoError(t, err)
			batches, err = item.Init(ctx, position, batches)
			require.NoError(t, err)
			require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
			waitHerdrReady(ctx, t, bar)
			agents := []herdr.Agent{
				{Address: "idle", Status: "idle"}, {Address: "error", Status: "error"},
				{Address: "done", Status: "done"}, {Address: "work", Status: "working"},
				{Address: "wait", Status: "blocked"}, {Address: "unknown-b", Status: "future"},
				{Address: "unknown-a", Status: "future"},
			}
			require.NoError(t, item.Render(ctx, agents, true))
			requireHerdrCoordinates(ctx, t, bar, position, []string{
				agentItemName("work"), agentItemName("wait"), agentItemName("unknown-a"),
				"herdr.group.done", "herdr.group.error", "herdr.group.idle", "herdr.overflow",
			})
			for _, status := range []string{"done", "error", "idle", "working"} {
				agents = []herdr.Agent{
					{Address: "work", Status: status}, {Address: "other", Status: "working"},
				}
				require.NoError(t, item.Render(ctx, agents, true))
				last := "herdr.group." + status
				if status == "working" {
					last = agentItemName("work")
				}
				requireHerdrCoordinates(ctx, t, bar, position, []string{agentItemName("other"), last})
			}
		})
	}
}
