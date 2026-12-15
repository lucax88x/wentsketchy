package items

import (
	"context"
	"errors"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// AliasPresets maps widget names to native menu bar items, as listed by
// `sketchybar --query default_menu_items` without the trailing "(N)" counter.
// Where MenuBarAgent draws third-party status icons, an app's own menu bar
// window is often a hidden popover or login panel, not its icon, so no app
// is preset until its window is verified to be the icon.
func AliasPresets() map[string]string {
	return map[string]string{}
}

// AliasItem mirrors a native macOS menu bar item. SketchyBar draws a live copy
// of the item's window and forwards clicks to it, so the native menu opens.
type AliasItem struct {
	menuItem string
}

// NewAliasItem takes "owner" or "owner,name" as SketchyBar's --add alias does.
func NewAliasItem(menuItem string) (AliasItem, error) {
	menuItem = strings.TrimSpace(menuItem)
	if menuItem == "" {
		return AliasItem{}, errors.New("alias: menu item must not be empty")
	}
	return AliasItem{menuItem: menuItem}, nil
}

func (i AliasItem) Init(
	_ context.Context,
	position sketchybar.Position,
	batches Batches,
) (Batches, error) {
	options := sketchybar.ItemOptions{
		Display: displayActive,
		Padding: widgetPadding(),
	}
	batches = batch(batches, s("--add", "alias", i.menuItem, position))
	batches = batch(batches, m(s("--set", i.menuItem), options.ToArgs()))
	return batches, nil
}

func (i AliasItem) Update(
	_ context.Context,
	batches Batches,
	_ sketchybar.Position,
	_ *args.In,
) (Batches, error) {
	return batches, nil
}

var _ WentsketchyItem = (*AliasItem)(nil)
