package items_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type groupAerospace struct {
	aerospace.Aerospace
	tree    *aerospace.Tree
	focused string
}

func (a *groupAerospace) GetTree() *aerospace.Tree                       { return a.tree }
func (a *groupAerospace) GetFocusedWorkspaceID(_ context.Context) string { return a.focused }
func (*groupAerospace) GetFocusedApp() string                            { return "Herdr" }
func (*groupAerospace) RefreshTree(_ context.Context) error              { return nil }

func groupTree(first, second []int) *aerospace.Tree {
	windows := make(aerospace.IndexedWindows)
	for _, ids := range [][]int{first, second} {
		for _, id := range ids {
			windows[id] = &aerospace.Window{ID: id, App: "Herdr"}
		}
	}
	return &aerospace.Tree{
		Monitors: []*aerospace.Branch{{Monitor: 1, DisplayID: 1, Workspaces: []*aerospace.WorkspaceWithWindowIDs{
			{Workspace: "1", Windows: first},
			{Workspace: "2", Windows: second},
		}}},
		IndexedWindows: windows,
	}
}

func TestUnitAerospaceGroupInitialization(t *testing.T) {
	for _, focused := range []string{"1", "2"} {
		for _, windows := range [][]int{nil, {42}, {42, 43}} {
			t.Run(fmt.Sprintf("focused=%s/windows=%d", focused, len(windows)), func(t *testing.T) {
				data := &groupAerospace{tree: groupTree(windows, nil), focused: focused}
				item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, nil)
				batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
				require.NoError(t, err)
				expanded := focused == "1" && len(windows) > 0
				require.Contains(t, itemArgs(t, batches, "aerospace.bracket.1"), "background.drawing="+drawing(expanded))
				require.Contains(t, itemArgs(t, batches, "aerospace.bracket.2"), "background.drawing=off")
				require.Contains(t, itemArgs(t, batches, "aerospace.workspace.1"), "background.drawing=on")
				for _, id := range windows {
					name := fmt.Sprintf("aerospace.window.%d", id)
					require.Contains(t, itemArgs(t, batches, name), "drawing="+drawing(focused == "1"))
					// Hidden items retain a usable color for their next expansion.
					require.Contains(t, itemArgs(t, batches, name), "icon.color="+settings.Sketchybar.Aerospace.WindowFocusedColor)
				}
			})
		}
	}
}

func TestUnitAerospaceGroupFocusSwitches(t *testing.T) {
	data := &groupAerospace{tree: groupTree([]int{42}, []int{43, 44}), focused: "1"}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, nil)
	_, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	for _, focused := range []string{"2", "1", "2", "1"} {
		data.focused = focused
		batches, err := item.Update(t.Context(), nil, sketchybar.PositionLeft, &args.In{
			Name: items.AerospaceName, Event: "aerospace_workspace_change", Info: fmt.Sprintf(`{"focused":%q}`, focused),
		})
		require.NoError(t, err)
		for _, workspace := range data.tree.Monitors[0].Workspaces {
			expanded := workspace.Workspace == focused
			bracket := itemArgs(t, batches, "aerospace.bracket."+workspace.Workspace)
			require.Contains(t, bracket, "background.drawing="+drawing(expanded))
			// Even a transparent fill animation would re-enable a collapsed background on a later frame.
			require.NotContains(t, bracket, "background.color=0x00000000")
			for _, id := range workspace.Windows {
				opts := itemArgs(t, batches, fmt.Sprintf("aerospace.window.%d", id))
				require.Contains(t, opts, "drawing="+drawing(expanded))
				width := "width=0"
				if expanded {
					width = "width=32"
				}
				require.Contains(t, opts, width)
			}
		}
	}
}

func TestUnitAerospaceGroupWindowChanges(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	width, radius := 3, 12
	settings.Sketchybar.ItemBorderWidth, settings.Sketchybar.ItemRadius = &width, &radius
	data := &groupAerospace{tree: groupTree(nil, []int{42}), focused: "1"}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, nil)
	_, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)

	// Adding the first window opens the focused group and adds it to the bracket.
	data.tree = groupTree([]int{43}, []int{42})
	batches, err := item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.43"), "drawing=on")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.1"), "background.drawing=on")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.1"), "background.border_width=3")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.1"), "background.corner_radius=12")
	require.Contains(t, batches, []string{"--add", "bracket", "aerospace.bracket.1", "aerospace.workspace.1", "aerospace.window.43"})

	// Moving that window closes its old group and rebuilds both memberships.
	data.tree = groupTree(nil, []int{42, 43})
	batches, err = item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.43"), "drawing=off")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.1"), "background.drawing=off")
	for _, name := range []string{"aerospace.bracket.1", "aerospace.bracket.2"} {
		require.Contains(t, itemArgs(t, batches, name), "background.border_width=3")
		require.Contains(t, itemArgs(t, batches, name), "background.corner_radius=12")
	}
	require.Contains(t, batches, []string{"--add", "bracket", "aerospace.bracket.1", "aerospace.workspace.1"})
	require.Contains(t, batches, []string{
		"--add", "bracket", "aerospace.bracket.2", "aerospace.workspace.2", "aerospace.window.42", "aerospace.window.43",
	})

	// A reconciliation also restores visibility when focus has changed.
	data.focused = "2"
	batches, err = item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.42"), "drawing=on")
	require.Contains(t, itemArgs(t, batches, "aerospace.window.43"), "drawing=on")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.2"), "background.drawing=on")
	require.NotContains(t, batches, []string{"--remove", "aerospace.bracket.2"})

	// Moving away and then closing the remaining window hides the last outer border.
	data.tree = groupTree([]int{43}, []int{42})
	batches, err = item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.43"), "drawing=off")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.2"), "background.drawing=on")
	data.tree = groupTree([]int{43}, nil)
	batches, err = item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Contains(t, batches, []string{"--remove", "aerospace.window.42"})
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.2"), "background.drawing=off")
	require.Contains(t, batches, []string{"--add", "bracket", "aerospace.bracket.2", "aerospace.workspace.2"})
}

func drawing(visible bool) string {
	if visible {
		return "on"
	}
	return "off"
}
