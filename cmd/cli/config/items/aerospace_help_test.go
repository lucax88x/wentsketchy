package items_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type helpAerospace struct {
	workspaceIconAerospace
	bindings []aerospace.Binding
	err      error
	calls    int
	before   func()
}

func (a *helpAerospace) Bindings(context.Context) ([]aerospace.Binding, error) {
	a.calls++
	if a.before != nil {
		a.before()
	}
	return a.bindings, a.err
}

type helpBar struct {
	sketchybar.API
	visible bool
	batches []string
	token   string
}

func (bar *helpBar) PopupWatchScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*helpBar) ItemBounds(context.Context, string) ([]popupwatch.Rect, error) { return nil, nil }

func (bar *helpBar) PopupVisible(context.Context, string) (bool, error) { return bar.visible, nil }
func (bar *helpBar) PopupToken(context.Context, string) (string, error) {
	return bar.token, nil
}
func (bar *helpBar) Run(_ context.Context, batch []string) error {
	bar.batches = append(bar.batches, batch...)
	for index := 0; index+1 < len(batch); index++ {
		if batch[index] != "--set" {
			continue
		}
		for _, property := range batch[index+2:] {
			if strings.HasPrefix(property, "--") {
				break
			}
			if batch[index+1] == "aerospace.help" && strings.HasPrefix(property, "popup.drawing=") {
				bar.visible = property == "popup.drawing=on"
			}
			if batch[index+1] == "aerospace.help.body" && strings.HasPrefix(property, "script=") {
				bar.token = strings.TrimPrefix(strings.TrimPrefix(property, "script="), ": ")
			}
		}
	}
	return nil
}

func (bar *helpBar) QueryBar(context.Context) (query.Bar, error) {
	names := []string{"aerospace.help", "aerospace.help.body", "aerospace.help.dismiss"}
	for index := 0; index+2 < len(bar.batches); index++ {
		if bar.batches[index] == "--add" && !slices.Contains(names, bar.batches[index+2]) {
			names = append(names, bar.batches[index+2])
		}
	}
	return query.Bar{Items: names}, nil
}

func helpArgs(t *testing.T, batch []string, name string) []string {
	t.Helper()
	found := make(map[string]string)
	for i := 0; i+1 < len(batch); i++ {
		if batch[i] == "--set" && batch[i+1] == name {
			end := i + 2
			for end < len(batch) && !strings.HasPrefix(batch[end], "--") {
				end++
			}
			for _, property := range batch[i+2 : end] {
				key, _, _ := strings.Cut(property, "=")
				found[key] = property
			}
		}
	}
	if len(found) > 0 {
		return slices.Sorted(maps.Values(found))
	}
	t.Fatalf("missing item %s", name)
	return nil
}

func TestUnitAerospaceHelp(t *testing.T) {
	api := &helpAerospace{}
	for i := range 32 {
		api.bindings = append(api.bindings, aerospace.Binding{
			Mode: "main", Shortcut: fmt.Sprintf("alt-%02d", i), Command: "exec-and-forget echo 'hello world'",
		})
	}
	bar := &helpBar{}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), api, bar)
	require.NoError(t, item.Help(t.Context(), "toggle", 0))
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.title"), "label=AeroSpace bindings — 1/3")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.row.0"), "label=[main] exec-and-forget echo 'hello world'")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.previous"), "drawing=off")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.next"), "drawing=on")
	require.NoError(t, item.Help(t.Context(), "page", 99))
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.row.0"), "icon=alt-30")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.row.2"), "drawing=on")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.row.2"), "label=")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.next"), "drawing=off")
	api.bindings = api.bindings[:1]
	require.NoError(t, item.Help(t.Context(), "page", 2))
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.title"), "label=AeroSpace bindings — 1/1")
	api.bindings = nil
	require.NoError(t, item.Help(t.Context(), "page", -1))
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.title"), "label=AeroSpace bindings")
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.header"), "label=No AeroSpace bindings configured")
	api.err = errors.New("server unavailable")
	require.NoError(t, item.Help(t.Context(), "page", 0))
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.header"), "label=Could not load bindings — close and reopen to retry")
	calls := api.calls
	bar.visible = true
	require.NoError(t, item.Help(t.Context(), "toggle", 0))
	require.Contains(t, helpArgs(t, bar.batches, "aerospace.help"), "popup.drawing=off")
	require.ElementsMatch(t, []string{"updates=off", "script="}, helpArgs(t, bar.batches, "aerospace.help.dismiss"))
	require.Equal(t, calls, api.calls, "closing must not query AeroSpace")
	require.NoError(t, item.Help(t.Context(), "close", 0))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, item.Help(ctx, "page", 0), context.Canceled)
}

func TestUnitAerospaceHelpInitialization(t *testing.T) {
	api := workspaceIconAerospace{tree: &aerospace.Tree{}}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), api, nil)
	batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	var popupHidden bool
	for _, row := range batches {
		if len(row) > 2 && row[0] == "--set" && row[1] == "aerospace.help" {
			popupHidden = popupHidden || slices.Contains(row, "popup.drawing=off")
		}
	}
	require.True(t, popupHidden)
	require.Contains(t, itemArgs(t, batches, "aerospace.help"), "background.drawing=off")
	require.Contains(t, itemArgs(t, batches, "aerospace.help"), "background.border_width=0")
	require.Contains(t, itemArgs(t, batches, "aerospace.help"), "icon=")
	for _, batch := range batches {
		require.NotContains(t, batch, "icon.background.image=app.bobko.aerospace")
		require.NotContains(t, batch, "aerospace.help.row.14")
		require.NotContains(t, batch, "aerospace.help.row.0")
	}
}

func TestUnitAerospaceHelpDisabled(t *testing.T) {
	api := &helpAerospace{workspaceIconAerospace: workspaceIconAerospace{tree: &aerospace.Tree{}}}
	bar := &helpBar{}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), api, bar)
	item.SetHelpEnabled(false)
	batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	for _, batch := range batches {
		require.NotContains(t, batch, "aerospace.help")
	}
	require.NoError(t, item.Help(t.Context(), "toggle", 0))
	require.Zero(t, api.calls)
	require.Empty(t, bar.batches)
}

func TestUnitAerospaceHelpLoadingOnlyForSlowBindings(t *testing.T) {
	for _, slow := range []bool{false, true} {
		t.Run(map[bool]string{false: "fast", true: "slow"}[slow], func(t *testing.T) {
			bar := &helpBar{}
			api := &helpAerospace{bindings: []aerospace.Binding{{Shortcut: "alt-a", Mode: "main", Command: "focus left"}}}
			if slow {
				// Longer than the grace period; the collector must not touch the bar meanwhile.
				api.before = func() { time.Sleep(300 * time.Millisecond) }
			}
			item := items.NewAerospaceItem(testutils.CreateTestLogger(), api, bar)
			require.NoError(t, item.Help(t.Context(), "toggle", 0))
			if slow {
				require.Contains(t, bar.batches, "label=Loading…")
			} else {
				require.NotContains(t, bar.batches, "label=Loading…")
			}
			require.True(t, bar.visible)
			require.Contains(t, helpArgs(t, bar.batches, "aerospace.help.row.0"), "icon=alt-a")
			require.Empty(t, bar.token)
		})
	}
}
