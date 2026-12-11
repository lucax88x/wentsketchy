//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func requireNativeDisplayLayout(ctx context.Context, t *testing.T, bar namedHerdrBar, tree *aerospace.Tree, focused string) {
	t.Helper()
	inventory, err := bar.QueryBar(ctx)
	require.NoError(t, err)
	var expected []string
	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			names := []string{"aerospace.workspace." + workspace.Workspace}
			for _, id := range workspace.Windows {
				names = append(names, fmt.Sprintf("aerospace.window.%d", id))
			}
			names = append(names, "aerospace.spacer."+workspace.Workspace)
			for _, name := range names {
				out, err := bar.output(ctx, "--query", name)
				require.NoError(t, err)
				var state struct {
					Geometry struct {
						DisplayMask uint64 `json:"associated_display_mask"`
						Drawing     string `json:"drawing"`
					} `json:"geometry"`
				}
				require.NoError(t, json.Unmarshal(out, &state))
				require.Equal(t, uint64(1)<<monitor.DisplayID, state.Geometry.DisplayMask, name)
				if strings.HasPrefix(name, "aerospace.window.") {
					require.Equal(t, drawing(workspace.Workspace == focused), state.Geometry.Drawing, name)
				}
			}
			expected = append(expected, names...)
		}
	}
	var actual []string
	for _, name := range inventory.Items {
		if strings.HasPrefix(name, "aerospace.workspace.") || strings.HasPrefix(name, "aerospace.window.") ||
			strings.HasPrefix(name, "aerospace.spacer.") {
			actual = append(actual, name)
		}
	}
	require.Equal(t, expected, actual)
}

func TestIntegrationAerospaceLiveDisplayPlacement(t *testing.T) {
	testutils.RequireNativeSession(t)
	ctx, bar := isolatedHerdrBar(t)
	logger := testutils.CreateTestLogger()
	api := aerospace.NewAPI(logger, command.NewCommand(logger))
	data := aerospace.New(logger, api, aerospace.NewTreeBuilder(logger, api))
	require.NoError(t, data.RefreshTree(ctx))
	item := items.NewAerospaceItem(logger, data, bar)
	item.SetHelpEnabled(false)
	batches, err := item.Init(ctx, sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	requireNativeDisplayLayout(ctx, t, bar, data.GetTree(), data.GetFocusedWorkspaceID(ctx))
	batches, err = item.CheckTree(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	requireNativeDisplayLayout(ctx, t, bar, data.GetTree(), data.GetFocusedWorkspaceID(ctx))
}

func TestIntegrationAerospaceDisplayReassignment(t *testing.T) {
	testutils.RequireNativeSession(t)
	ctx, bar := isolatedHerdrBar(t)
	data := &displayAerospace{groupAerospace: &groupAerospace{tree: displayTree([]int{2, 1}), focused: "2"}}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, bar)
	item.SetHelpEnabled(false)
	batches, err := item.Init(ctx, sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	requireNativeDisplayLayout(ctx, t, bar, data.tree, data.focused)
	for _, focused := range []string{"1", "2"} {
		data.focused = focused
		batches, err = item.Update(ctx, nil, sketchybar.PositionLeft, &args.In{
			Name: items.AerospaceName, Event: "aerospace_workspace_change", Info: fmt.Sprintf(`{"focused":%q}`, focused),
		})
		require.NoError(t, err)
		require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
		requireNativeDisplayLayout(ctx, t, bar, data.tree, data.focused)
	}
	data.next = movedDisplayTree()
	batches, err = item.CheckTree(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	requireNativeDisplayLayout(ctx, t, bar, data.tree, data.focused)
	for _, displays := range [][]int{{1}, {1, 2}, {2, 1}} {
		data.next = displayTree(displays)
		batches, err = item.Update(ctx, nil, sketchybar.PositionLeft, &args.In{
			Name: items.AerospaceName, Event: "display_change",
		})
		require.NoError(t, err)
		require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
		requireNativeDisplayLayout(ctx, t, bar, data.tree, data.focused)
	}
}
