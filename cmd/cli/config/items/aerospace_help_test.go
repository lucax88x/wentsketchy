package items_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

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

func (bar *helpBar) MenuScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*helpBar) ItemBounds(context.Context, string) ([]popupwatch.Rect, error) { return nil, nil }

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

func TestUnitAerospaceHelpInitialization(t *testing.T) {
	api := workspaceIconAerospace{tree: &aerospace.Tree{}}
	item := items.NewAerospaceItem(testutils.CreateTestLogger(), api, nil)
	batches, err := item.Init(t.Context(), sketchybar.PositionLeft, nil)
	require.NoError(t, err)
	require.Contains(t, itemArgs(t, batches, "aerospace.help"), "background.drawing=off")
	require.Contains(t, itemArgs(t, batches, "aerospace.help"), "background.border_width=0")
	require.Contains(t, itemArgs(t, batches, "aerospace.help"), "icon=")
	for _, batch := range batches {
		require.NotContains(t, batch, "icon.background.image=app.bobko.aerospace")
		require.NotContains(t, strings.Join(batch, " "), "popup.")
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
	require.NoError(t, item.NativeHelp(t.Context()))
	require.Zero(t, api.calls)
	require.Empty(t, bar.batches)
}
