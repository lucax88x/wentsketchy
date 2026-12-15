//nolint:testpackage // Verify workspace reconciliation stays in the serial event loop.
package commands

import (
	"context"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/stretchr/testify/require"
)

type workspaceLoopAerospace struct{ aerospace.Aerospace }

func (workspaceLoopAerospace) SetFocusedWorkspaceID(string) {}

type workspaceLoopItem struct {
	items.WentsketchyItem
	updates chan string
}

func (item workspaceLoopItem) Update(
	_ context.Context, batches items.Batches, _ sketchybar.Position, input *args.In,
) (items.Batches, error) {
	item.updates <- input.Event
	return batches, nil
}

func TestUnitWorkspaceSwitchSchedulesReconciliation(t *testing.T) {
	di, _ := loopDependencies([]string{"aerospace"})
	updates := make(chan string, 4)
	di.Config.IndexedItems["aerospace"] = workspaceLoopItem{updates: updates}
	di.Aerospace = workspaceLoopAerospace{}
	stream := make(chan barEvent, 1)
	stream <- barEvent{Kind: "focused-workspace-changed", Workspace: "2", Prev: "1"}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- (&barLoop{di: di}).run(ctx, stream, nil) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(time.Second):
			t.Error("serial loop did not stop")
		}
	})
	for _, expected := range []string{"aerospace_workspace_change", "space_windows_change"} {
		select {
		case actual := <-updates:
			require.Equal(t, expected, actual)
		case <-time.After(time.Second):
			t.Fatalf("missing %s update", expected)
		}
	}
}

func TestUnitRefreshDeadline(t *testing.T) {
	loop := &barLoop{popups: items.NewPopupWatcher(nil)}
	now := time.Now()
	require.Zero(t, loop.nextRefresh(now))
	loop.aerospaceDirty = true
	require.Equal(t, now.Add(100*time.Millisecond), loop.nextRefresh(now))
	loop.aerospaceDirty = false
	loop.herdrDirty, loop.herdrRetryAfter = true, now.Add(time.Second)
	require.Equal(t, loop.herdrRetryAfter, loop.nextRefresh(now))
	loop.popups.Update(popupwatch.Entry{Host: "wifi", Width: 1, Bounds: []popupwatch.Rect{{Width: 1, Height: 1}}})
	require.Equal(t, now.Add(100*time.Millisecond), loop.nextRefresh(now))
}
