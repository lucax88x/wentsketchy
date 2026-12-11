package items_test

import (
	"context"
	"slices"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type workspaceIconAerospace struct {
	aerospace.Aerospace
	tree *aerospace.Tree
}

func TestUnitAerospaceConfiguredColors(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	border, foreground, muted, focused := "0xff494d64", "0xff1e1e2e", "0xff3c3e4f", "0xff181926"
	unfocusedBackground := "0xff313244"
	focusedBackground := settings.Defaults().Aerospace.WorkspaceFocusedBackgroundColor
	settings.Sketchybar = (config.ColorOverrides{
		Border: &border, Foreground: &foreground, MutedForeground: &muted, FocusedForeground: &focused,
		UnfocusedWorkspaceBackground: &unfocusedBackground,
	}).Apply(settings.Defaults())
	tree := &aerospace.Tree{
		Monitors: []*aerospace.Branch{{Monitor: 1, DisplayID: 1, Workspaces: []*aerospace.WorkspaceWithWindowIDs{
			{Workspace: "scratch", Windows: []int{42, 43}},
			{Workspace: "1"},
		}}},
		IndexedWindows: aerospace.IndexedWindows{
			42: {ID: 42, App: "Terminal"},
			43: {ID: 43, App: "Herdr"},
		},
	}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), workspaceIconAerospace{tree: tree}, nil)
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	require.Contains(t, batches[0], "icon.color="+foreground)
	require.Contains(t, batches[0], "label.color="+foreground)
	require.Contains(t, batches[0], "background.border_color="+border)
	batches, err = item.Init(t.Context(), sketchybar.PositionLeft, batches)
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.scratch"), "icon.color="+focused)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.1"), "icon.color="+muted)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.1"), "background.color="+unfocusedBackground)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.scratch"), "background.color="+focusedBackground)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.42"), "icon.color="+focused)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.43"), "icon.color="+muted)
	require.Contains(t, itemArgs(t, batches, "aerospace.window.43"), "icon=:herdr:")
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.scratch"), "background.border_color="+border)

	batches, err = item.Update(t.Context(), nil, sketchybar.PositionLeft, &args.In{
		Name: items.AerospaceName, Event: "aerospace_workspace_change", Info: `{"focused":"1","prev":"scratch"}`,
	})
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.1"), "icon.color="+focused)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.scratch"), "icon.color="+muted)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.scratch"), "background.color="+unfocusedBackground)
	require.Contains(t, itemArgs(t, batches, "aerospace.workspace.1"), "background.color="+focusedBackground)
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.1"), "background.border_color="+border)
	require.Contains(t, itemArgs(t, batches, "aerospace.bracket.scratch"), "background.border_color="+border)
}

func itemArgs(t *testing.T, batches items.Batches, name string) []string {
	t.Helper()
	index := slices.IndexFunc(batches, func(args []string) bool {
		set := slices.Index(args, "--set")
		return set >= 0 && set+1 < len(args) && args[set+1] == name
	})
	require.NotEqual(t, -1, index, "missing settings for %s", name)
	return batches[index]
}

func (a workspaceIconAerospace) GetTree() *aerospace.Tree {
	return a.tree
}

func (workspaceIconAerospace) GetFocusedWorkspaceID(_ context.Context) string {
	return "scratch"
}

func (workspaceIconAerospace) GetFocusedApp() string {
	return "Terminal"
}

func TestUnitAerospaceInitWorkspaceIcons(t *testing.T) {
	// Exercise an explicitly empty mapping as well as an absent mapping.
	originalIcon, hadIcon := icons.Workspace["empty-icon"]
	icons.Workspace["empty-icon"] = ""
	t.Cleanup(func() {
		if hadIcon {
			icons.Workspace["empty-icon"] = originalIcon
		} else {
			delete(icons.Workspace, "empty-icon")
		}
	})

	tree := &aerospace.Tree{
		Monitors: []*aerospace.Branch{{
			Monitor: 1, DisplayID: 1,
			Workspaces: []*aerospace.WorkspaceWithWindowIDs{
				{Workspace: "1"},
				{Workspace: "9"},
				{Workspace: "scratch", Windows: []int{42}},
				{Workspace: "empty-icon"},
			},
		}},
		IndexedWindows: aerospace.IndexedWindows{42: {ID: 42, App: "Terminal"}},
	}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), workspaceIconAerospace{tree: tree}, nil)
	batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)

	for _, tc := range []struct{ workspace, icon string }{
		{"1", icons.Chat},
		{"9", ""},
		{"scratch", "scratch"},
		{"empty-icon", "empty-icon"},
	} {
		t.Run(tc.workspace, func(t *testing.T) {
			name := "aerospace.workspace." + tc.workspace
			require.Contains(t, batches, []string{"--add", "item", name, sketchybar.PositionLeft})
			index := slices.IndexFunc(batches, func(args []string) bool {
				return len(args) >= 2 && args[0] == "--set" && args[1] == name
			})
			require.NotEqual(t, -1, index)
			require.Contains(t, batches[index], "icon="+tc.icon)
			require.Contains(t, batches[index], `click_script=aerospace workspace "`+tc.workspace+`"`)
		})
	}
	// An unmapped workspace must keep its windows, and rendering must continue afterward.
	require.Contains(t, batches, []string{"--add", "item", "aerospace.window.42", sketchybar.PositionLeft})
	require.Contains(t, batches, []string{"--add", "item", "aerospace.spacer.empty-icon", sketchybar.PositionLeft})
}
