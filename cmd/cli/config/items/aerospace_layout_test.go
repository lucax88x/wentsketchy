package items_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type displayAerospace struct {
	*groupAerospace
	next      *aerospace.Tree
	refreshes int
}

func (data *displayAerospace) RefreshTree(context.Context) error {
	data.refreshes++
	if data.next != nil {
		data.tree, data.next = data.next, nil
	}
	return nil
}

func displayTree(displays []int) *aerospace.Tree {
	tree := &aerospace.Tree{IndexedWindows: make(aerospace.IndexedWindows)}
	workspaces := [][]int{{1, 3, 6, 9}, {2, 4, 5, 7, 8, 10}, {10}}
	if len(displays) == 1 {
		workspaces = [][]int{{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}
	} else if len(displays) == 3 {
		workspaces[1] = []int{2, 4, 5, 7, 8}
	}
	for i, display := range displays {
		monitor := &aerospace.Branch{Monitor: i + 1, DisplayID: display}
		for _, id := range workspaces[i] {
			workspace := &aerospace.WorkspaceWithWindowIDs{Workspace: strconv.Itoa(id)}
			if id != 9 {
				workspace.Windows = []int{100 + id}
				tree.IndexedWindows[100+id] = &aerospace.Window{ID: 100 + id, App: "Herdr"}
			}
			monitor.Workspaces = append(monitor.Workspaces, workspace)
		}
		tree.Monitors = append(tree.Monitors, monitor)
	}
	return tree
}

func movedDisplayTree() *aerospace.Tree {
	tree := displayTree([]int{2, 1})
	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			switch workspace.Workspace {
			case "1":
				workspace.Windows = append(workspace.Windows, 102)
			case "2":
				workspace.Windows = []int{199}
			case "4":
				workspace.Windows = nil
			}
		}
	}
	delete(tree.IndexedWindows, 104)
	tree.IndexedWindows[199] = &aerospace.Window{ID: 199, App: "Herdr"}
	return tree
}

func TestUnitAerospaceWindowDisplayChanges(t *testing.T) {
	data := &displayAerospace{groupAerospace: &groupAerospace{tree: displayTree([]int{2, 1}), focused: "2"}}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, nil)
	item.SetHelpEnabled(false)
	_, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	data.next = movedDisplayTree()
	batches, err := item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	requireDisplayLayout(t, batches, data.tree)
	require.Contains(t, batches, []string{"--remove", "aerospace.window.104"})
	require.Contains(t, batches, []string{"--add", "item", "aerospace.window.199", sketchybar.PositionLeft})
	require.Contains(t, itemArgs(t, batches, "aerospace.window.102"), "display=2")
	require.Contains(t, itemArgs(t, batches, "aerospace.window.199"), "display=1")
}

func requireDisplayLayout(t *testing.T, batches items.Batches, tree *aerospace.Tree) {
	t.Helper()
	var expectedOrder, actualOrder []string
	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			label := "aerospace.workspace." + workspace.Workspace
			spacer := "aerospace.spacer." + workspace.Workspace
			names := []string{label}
			for _, id := range workspace.Windows {
				names = append(names, fmt.Sprintf("aerospace.window.%d", id))
			}
			names = append(names, spacer)
			for _, name := range names {
				require.Contains(t, itemArgs(t, batches, name), fmt.Sprintf("display=%d", monitor.DisplayID), name)
			}
			expectedOrder = append(expectedOrder, names...)
		}
	}
	previous := "aerospace.spacer"
	started := false
	for _, argv := range batches {
		if len(argv) != 4 || argv[0] != "--move" {
			continue
		}
		if argv[3] == "aerospace.spacer" {
			started = true
		}
		if !started {
			continue
		}
		require.Equal(t, "after", argv[2])
		require.Equal(t, previous, argv[3], "workspace groups must stay contiguous")
		actualOrder = append(actualOrder, argv[1])
		previous = argv[1]
	}
	require.Equal(t, expectedOrder, actualOrder)
}

func requireFocusedDisplay(t *testing.T, batches items.Batches, tree *aerospace.Tree, focused string) {
	t.Helper()
	for _, monitor := range tree.Monitors {
		for _, workspace := range monitor.Workspaces {
			for _, id := range workspace.Windows {
				opts := itemArgs(t, batches, fmt.Sprintf("aerospace.window.%d", id))
				require.Contains(t, opts, fmt.Sprintf("display=%d", monitor.DisplayID))
				require.Contains(t, opts, "drawing="+drawing(workspace.Workspace == focused))
			}
		}
	}
}

func TestUnitAerospaceDisplayPlacement(t *testing.T) {
	for _, displays := range [][]int{{1}, {2, 1}, {3, 1, 2}} {
		t.Run(fmt.Sprint(displays), func(t *testing.T) {
			data := &displayAerospace{groupAerospace: &groupAerospace{tree: displayTree(displays), focused: "2"}}
			item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, nil)
			item.SetHelpEnabled(false)
			batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
			require.NoError(t, err)
			requireDisplayLayout(t, batches, data.tree)
			for _, focused := range []string{"1", "2"} {
				data.focused = focused
				batches, err = item.Update(t.Context(), nil, sketchybar.PositionLeft, &args.In{
					Name: items.AerospaceName, Event: "aerospace_workspace_change", Info: fmt.Sprintf(`{"focused":%q}`, focused),
				})
				require.NoError(t, err)
				requireFocusedDisplay(t, batches, data.tree, focused)
			}
			// Reconciliation must update labels and empty-workspace spacers as well as windows.
			data.next = displayTree(displays)
			for _, monitor := range data.next.Monitors {
				monitor.DisplayID = len(displays) + 1 - monitor.DisplayID
			}
			batches, err = item.Update(t.Context(), nil, sketchybar.PositionLeft, &args.In{
				Name: items.AerospaceName, Event: "display_change",
			})
			require.NoError(t, err)
			require.Equal(t, 1, data.refreshes, "display changes must query current assignments")
			if len(displays) == 1 {
				require.Empty(t, batches)
			} else {
				requireDisplayLayout(t, batches, data.tree)
			}
			// Disconnect all external displays, then reconnect with the original numbering.
			for _, next := range []*aerospace.Tree{displayTree([]int{1}), displayTree(displays)} {
				data.next = next
				batches, err = item.CheckTree(t.Context(), nil)
				require.NoError(t, err)
				if len(displays) == 1 {
					require.Empty(t, batches)
				} else {
					requireDisplayLayout(t, batches, data.tree)
				}
			}
		})
	}
}

type focusTestBar struct {
	sketchybar.API
	writes    [][]string
	inventory []string
	err       error
}

func (bar *focusTestBar) Run(_ context.Context, args []string) error {
	bar.writes = append(bar.writes, args)
	return bar.err
}
func (bar *focusTestBar) QueryBar(context.Context) (query.Bar, error) {
	return query.Bar{Items: bar.inventory}, nil
}

func TestUnitFocusDeltaAndRecovery(t *testing.T) {
	var ids []int
	for id := 1; id <= 40; id++ {
		ids = append(ids, id)
	}
	data := &groupAerospace{tree: groupTree(ids, nil), focused: "1"}
	bar := &focusTestBar{}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), data, bar)
	_, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	require.NoError(t, item.FocusWindow(t.Context(), 1))
	require.Len(t, bar.writes, 1)
	require.Len(t, bar.writes[0], 3*40, "initial window colors are unknown")
	require.NoError(t, item.FocusWindow(t.Context(), 1))
	require.Len(t, bar.writes, 1)
	require.NoError(t, item.FocusWindow(t.Context(), 2))
	require.Len(t, bar.writes[1], 6)
	require.Equal(t, "aerospace.window.1", bar.writes[1][1])
	require.Equal(t, "aerospace.window.2", bar.writes[1][4])
	bar.err = errors.New("partial write")
	require.ErrorIs(t, item.FocusWindow(t.Context(), 3), bar.err)
	bar.err = nil
	require.NoError(t, item.FocusWindow(t.Context(), 3))
	require.Len(t, bar.writes[3], 3*40)
	data.tree = groupTree(slices.Clone(ids), nil)
	batches, err := item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Empty(t, batches)

	// The failed batch left only part of the old layout on the bar.
	bar.inventory = []string{"aerospace.spacer", "aerospace.workspace.1", "aerospace.window.70", "aerospace.help"}
	item.InvalidateWrite()
	data.tree = groupTree([]int{3}, nil)
	batches, err = item.CheckTree(t.Context(), nil)
	require.NoError(t, err)
	require.Contains(t, batches, []string{"--remove", "aerospace.window.70"})
	require.NotContains(t, batches, []string{"--remove", "aerospace.help"})
	require.NotContains(t, batches, []string{"--add", "item", "aerospace.spacer", sketchybar.PositionLeft})
	require.Contains(t, batches, []string{"--add", "item", "aerospace.window.3", sketchybar.PositionLeft})
}
