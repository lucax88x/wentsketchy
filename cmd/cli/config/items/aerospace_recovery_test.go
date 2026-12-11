package items_test

import (
	"context"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type lateAerospace struct {
	aerospace.Aerospace
	tree *aerospace.Tree
}

func (data *lateAerospace) GetTree() *aerospace.Tree                { return data.tree }
func (*lateAerospace) GetFocusedWorkspaceID(context.Context) string { return "1" }
func (*lateAerospace) GetFocusedApp() string                        { return "" }
func (data *lateAerospace) RefreshTree(context.Context) error {
	data.tree = &aerospace.Tree{Monitors: []*aerospace.Branch{{Monitor: 1, DisplayID: 1,
		Workspaces: []*aerospace.WorkspaceWithWindowIDs{{Workspace: "1"}},
	}}}
	return nil
}

func TestUnitAerospaceRecoveryAfterUnavailableStartup(t *testing.T) {
	data := &lateAerospace{}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, nil)
	item.SetHelpEnabled(false)
	batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	require.Empty(t, batches)
	// A workspace event before the initial reconciliation must build the missing items.
	batches, err = item.Update(t.Context(), nil, sketchybar.PositionLeft,
		&args.In{Name: items.AerospaceName, Event: "aerospace_workspace_change", Info: `{"focused":"1"}`})
	require.NoError(t, err)
	require.Contains(t, batches, []string{"--add", "item", "aerospace.workspace.1", sketchybar.PositionLeft})
	batches, err = item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.NotContains(t, batches, []string{"--add", "item", "aerospace.workspace.1", sketchybar.PositionLeft})
}
