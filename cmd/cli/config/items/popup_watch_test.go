//nolint:testpackage // Verify pointer dismissal and native frame rechecks without synthesizing input.
package items

import (
	"context"
	"errors"
	"testing"

	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/stretchr/testify/require"
)

type pointerTestBar struct {
	*processPopupBar
	bounds  map[string][]popupwatch.Rect
	queries int
}

func (bar *pointerTestBar) QueryBar(ctx context.Context) (query.Bar, error) {
	bar.queries++
	return bar.processPopupBar.QueryBar(ctx)
}

func (bar *pointerTestBar) ItemBounds(_ context.Context, name string) ([]popupwatch.Rect, error) {
	bar.queries++
	return append([]popupwatch.Rect(nil), bar.bounds[name]...), nil
}

func pointerTestWatcher(t *testing.T) (*PopupWatcher, *pointerTestBar, *popupwatch.Pointer) {
	t.Helper()
	bar := &pointerTestBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{
		cpuItemPercentName: {"popup.drawing": "on"}, cpuItemPercentName + ".body": {"script": ": pending"},
		cpuItemPercentName + ".dismiss": {"updates": "on"},
	}}, bounds: map[string][]popupwatch.Rect{
		cpuItemPercentName + ".body": {{X: 100, Y: 101, Width: 1, Height: 200}},
		cpuItemPercentName:           {{X: 550, Y: 50, Width: 100, Height: 35}},
		cpuItemSysName:               {{X: 650, Y: 50, Width: 32, Height: 35}},
	}}
	view := cpuProcessPopup()
	bounds, err := view.pointerBounds(t.Context(), bar)
	require.NoError(t, err)
	watcher := NewPopupWatcher(bar)
	watcher.Update(popupwatch.Entry{Host: cpuItemPercentName, Width: 540, Bounds: bounds})
	pointer := &popupwatch.Pointer{Point: popupwatch.Point{X: 200, Y: 200}}
	watcher.pointer = func() (popupwatch.Pointer, bool) { return *pointer, true }
	// The pointer starts inside, as it does after a click on the card.
	require.NoError(t, watcher.Check(t.Context(), nil))
	bar.queries = 0
	return watcher, bar, pointer
}

func TestUnitPopupPointerStaysInsideWithoutCommands(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	for _, point := range []popupwatch.Point{{X: 200, Y: 200}, {X: 300, Y: 295}, {X: 575, Y: 60}, {X: 665, Y: 60}} {
		pointer.Point = point
		require.NoError(t, watcher.Check(t.Context(), nil))
	}
	require.Zero(t, bar.queries, "moving between the card, content, and footer must not run commands")
	require.Equal(t, "on", bar.props[cpuItemPercentName]["popup.drawing"])
}

func TestUnitPopupPointerExitClosesAndInvalidatesLoad(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	pointer.Point = popupwatch.Point{X: 1000, Y: 600}
	require.NoError(t, watcher.Check(t.Context(), bar.QueryBar))
	require.Equal(t, 6, bar.queries, "one inventory and five CPU bounds queries")
	require.False(t, watcher.Active())
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
	require.Equal(t, "off", bar.props[cpuItemPercentName+".body"]["popup.drawing"])
	require.Empty(t, bar.props[cpuItemPercentName+".body"]["script"])
	require.Empty(t, watcher.entries)
	queries := bar.queries
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Equal(t, queries, bar.queries, "closed popups must stop pointer checks")
}

func TestUnitPopupOutsideClickRechecksMovedFrames(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	// The pointer is inside stale bounds, but the native popup has moved away.
	bar.bounds[cpuItemPercentName+".body"] = []popupwatch.Rect{{X: 1100, Y: 101, Width: 1, Height: 200}}
	pointer.Pressed = true
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
}

func TestUnitPopupPointerRechecksBeforeClosing(t *testing.T) {
	watcher, bar, _ := pointerTestWatcher(t)
	samples := 0
	watcher.pointer = func() (popupwatch.Pointer, bool) {
		samples++
		if samples == 1 {
			return popupwatch.Pointer{Point: popupwatch.Point{X: 1000, Y: 600}}, true
		}
		return popupwatch.Pointer{Point: popupwatch.Point{X: 200, Y: 200}}, true
	}
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Equal(t, "on", bar.props[cpuItemPercentName]["popup.drawing"])
}

func TestUnitPopupPointerSessionLossPreventsWrites(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	pointer.Point = popupwatch.Point{X: 1000, Y: 600}
	ended := errors.New("session replaced")
	require.ErrorIs(t, watcher.Check(t.Context(), func(context.Context) (query.Bar, error) { return query.Bar{}, ended }), ended)
	require.Zero(t, bar.queries)
	require.Equal(t, "on", bar.props[cpuItemPercentName]["popup.drawing"])
}

func TestUnitPopupPointerHandlesRemovedItems(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	delete(bar.props, cpuItemPercentName)
	delete(bar.props, cpuItemPercentName+".body")
	pointer.Point = popupwatch.Point{X: 1000, Y: 600}
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Empty(t, watcher.entries)
}

func TestUnitPopupShrinkingAwayFromPointerStaysOpen(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	// A shorter page moves the footer above the pointer that clicked Next.
	pointer.Point = popupwatch.Point{X: 300, Y: 295}
	require.NoError(t, watcher.Check(t.Context(), nil))
	shrunk := []popupwatch.Rect{{X: 100, Y: 100, Width: 541, Height: 150}}
	watcher.Update(popupwatch.Entry{Host: cpuItemPercentName, Width: 540, Bounds: shrunk})
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Zero(t, bar.queries)
	require.Equal(t, "on", bar.props[cpuItemPercentName]["popup.drawing"])
	// Leaving after re-entering the smaller popup still closes it.
	pointer.Point = popupwatch.Point{X: 300, Y: 200}
	require.NoError(t, watcher.Check(t.Context(), nil))
	pointer.Point = popupwatch.Point{X: 1000, Y: 600}
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
	require.False(t, watcher.Active())
}

func TestUnitPopupOutsideClickClosesBeforePointerReenters(t *testing.T) {
	watcher, bar, pointer := pointerTestWatcher(t)
	shrunk := []popupwatch.Rect{{X: 100, Y: 100, Width: 541, Height: 150}}
	watcher.Update(popupwatch.Entry{Host: cpuItemPercentName, Width: 540, Bounds: shrunk})
	bar.bounds[cpuItemPercentName+".body"] = shrunk
	pointer.Point, pointer.Pressed = popupwatch.Point{X: 1000, Y: 600}, true
	require.NoError(t, watcher.Check(t.Context(), nil))
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
}
