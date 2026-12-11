package items

import (
	"strconv"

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
