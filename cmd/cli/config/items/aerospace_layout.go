package items

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// Reapply placement as well as order: monitor indices and workspace assignments
// can change without any window being added or removed.
func (item AerospaceItem) reconcileWorkspaceLayout(batches Batches, tree *aerospace.Tree) Batches {
	previous := "aerospace.spacer"
	for _, monitor := range tree.Monitors {
		placement := sketchybar.ItemOptions{Display: strconv.Itoa(monitor.DisplayID)}
		for _, workspace := range monitor.Workspaces {
			label := getSketchybarWorkspaceID(workspace.Workspace)
			spacer := getSketchybarSpacerID(workspace.Workspace)
			batches = batch(batches, m(s("--set", label), placement.ToArgs()))
			batches = batch(batches, m(s("--set", spacer), placement.ToArgs()))
			if rightToLeft(item.position) {
				batches = batch(batches, s("--move", spacer, "after", previous))
				previous = spacer
			}
			batches = batch(batches, s("--move", label, "after", previous))
			previous = label
			for _, windowID := range workspace.Windows {
				window := getSketchybarWindowID(windowID)
				batches = batch(batches, s("--move", window, "after", previous))
				previous = window
			}
			if !rightToLeft(item.position) {
				batches = batch(batches, s("--move", spacer, "after", previous))
				previous = spacer
			}
		}
	}
	return batches
}

// Tree snapshots are immutable after the builder publishes them.
func sameWorkspaceLayout(a, b *aerospace.Tree) bool {
	if a == nil || b == nil {
		return false
	}
	return slices.EqualFunc(a.Monitors, b.Monitors, func(x, y *aerospace.Branch) bool {
		return x.DisplayID == y.DisplayID && x.Monitor == y.Monitor &&
			slices.EqualFunc(x.Workspaces, y.Workspaces, func(p, q *aerospace.WorkspaceWithWindowIDs) bool {
				return p.Workspace == q.Workspace && slices.Equal(p.Windows, q.Windows)
			})
	})
}

func sameWorkspaceIDs(a, b *aerospace.Tree) bool {
	ids := make(map[string]bool)
	for _, monitor := range a.Monitors {
		for _, workspace := range monitor.Workspaces {
			ids[workspace.Workspace] = true
		}
	}
	for _, monitor := range b.Monitors {
		for _, workspace := range monitor.Workspaces {
			if !ids[workspace.Workspace] {
				return false
			}
			delete(ids, workspace.Workspace)
		}
	}
	return len(ids) == 0
}

// InvalidateLayout forces reconciliation on a new subscription.
func (item *AerospaceItem) InvalidateLayout() {
	item.repair = true
	item.focusKnown, item.focusApplied = false, false
}

// A failed write may have applied only part of the batch.
func (item *AerospaceItem) InvalidateWrite() {
	item.repair, item.focusApplied = true, false
}

func (item *AerospaceItem) rebuildTree(ctx context.Context, batches Batches) (Batches, error) {
	bar, err := item.sketchybar.QueryBar(ctx)
	if err != nil {
		return batches, err
	}
	// Preserve the ordering anchor and the independently managed shortcut help icon.
	for _, name := range bar.Items {
		if strings.HasPrefix(name, bracketItemPrefix+".") {
			batches = batch(batches, s("--remove", name))
		}
	}
	for _, name := range bar.Items {
		if strings.HasPrefix(name, workspaceItemPrefix+".") || strings.HasPrefix(name, windowItemPrefix+".") ||
			strings.HasPrefix(name, spacerItemPrefix+".") {
			batches = batch(batches, s("--remove", name))
		}
	}
	clear(item.windowIDs)
	item.repair = false
	item.focusApplied = item.focusKnown
	if !slices.Contains(bar.Items, "aerospace.spacer") {
		return item.applyTree(ctx, batches, item.position), nil
	}
	item.layout = item.aerospace.GetTree()
	item.layoutFocus = item.aerospace.GetFocusedWorkspaceID(ctx)
	return item.applyWorkspaces(ctx, batches, item.layout, item.layoutFocus, item.position), nil
}

func windowColor(id, focused int) string {
	if id == focused {
		return settings.Sketchybar.Aerospace.WindowFocusedColor
	}
	return settings.Sketchybar.Aerospace.WindowColor
}

func (item *AerospaceItem) restoreWindowFocus(batches Batches) Batches {
	if !item.focusKnown || item.focusApplied {
		return batches
	}
	for id := range item.windowIDs {
		batches = batch(batches, s("--set", getSketchybarWindowID(id), "icon.color="+windowColor(id, item.focusWindow)))
	}
	item.focusApplied = true
	return batches
}

// FocusWindow runs on the serial subscriber loop. Newly created windows inherit the latest focus.
func (item *AerospaceItem) FocusWindow(ctx context.Context, focused int) error {
	previous := item.focusWindow
	item.focusKnown, item.focusWindow = true, focused
	if item.repair {
		// The pending reconstruction applies this focus.
		return nil
	}
	var batches Batches
	if !item.focusApplied {
		batches = item.restoreWindowFocus(batches)
	} else if previous != focused {
		for _, id := range []int{previous, focused} {
			if _, exists := item.windowIDs[id]; exists {
				batches = batch(batches, s("--set", getSketchybarWindowID(id), "icon.color="+windowColor(id, focused)))
			}
		}
	}
	if len(batches) == 0 {
		return nil
	}
	if err := item.sketchybar.Run(ctx, Flatten(batches...)); err != nil {
		item.focusApplied = false
		return err
	}
	return nil
}
