package items

import (
	"context"
	"fmt"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

type MainIconItem struct {
}

func NewMainIconItem() MainIconItem {
	return MainIconItem{}
}

const mainIconItemName = "main_icon"

// ThemeMenuCommand is the callback command behind the main icon's theme menu.
const ThemeMenuCommand = "theme-menu"

// ThemeSelectAction applies the theme named by the menu row.
const ThemeSelectAction = "select"

// StyleSelectAction applies the style named by the menu row.
const StyleSelectAction = "style"

// ThemeToggleAction opens the theme menu.
const ThemeToggleAction = menuToggleAction

func (i MainIconItem) Init(
	_ context.Context,
	position sketchybar.Position,
	batches Batches,
) (Batches, error) {
	click, err := args.BuildCommand(ThemeMenuCommand, ThemeToggleAction)
	if err != nil {
		return batches, fmt.Errorf("main_icon: build theme menu command: %w", err)
	}
	mainIcon := sketchybar.ItemOptions{
		Display: "active",
		Padding: widgetPadding(),
		Icon: sketchybar.ItemIconOptions{
			Value: icons.Apple,
			Color: sketchybar.ColorOptions{
				Color: settings.Sketchybar.IconColor,
			},
		},
		Background: sketchybar.BackgroundOptions{
			Drawing: drawingOff,
		},
		ClickScript: click,
	}

	batches = batch(batches, s("--add", "item", mainIconItemName, position))
	batches = batch(batches, m(s("--set", mainIconItemName), mainIcon.ToArgs()))

	return batches, nil
}

func (i MainIconItem) Update(
	_ context.Context,
	batches Batches,
	_ sketchybar.Position,
	_ *args.In,
) (Batches, error) {
	return batches, nil
}

var _ WentsketchyItem = (*MainIconItem)(nil)
