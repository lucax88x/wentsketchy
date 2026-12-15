package items

import (
	"context"
	"fmt"
	"slices"
	"strconv"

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

// ThemeToggleAction opens or closes the theme menu.
const ThemeToggleAction = "toggle"

// ThemeCloseAction hides the theme menu.
const ThemeCloseAction = popupCloseAction

const themeCurrentMarker = "●"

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

	return themeMenu().init(batches), nil
}

func (i MainIconItem) Update(
	_ context.Context,
	batches Batches,
	_ sketchybar.Position,
	_ *args.In,
) (Batches, error) {
	return batches, nil
}

func themeMenu() popupView {
	// Theme rows, one style heading row, then style rows.
	view := newPopup(mainIconItemName, len(settings.Themes())+1+len(settings.Styles()))
	view.keyWidth, view.valueWidth = 190, 280
	return view
}

// ThemeMenu toggles or closes the theme picker. Each fresh callback reads the
// active theme from settings, so the marker follows the saved selection.
func (i MainIconItem) ThemeMenu(ctx context.Context, bar sketchybar.API, action string) error {
	view := themeMenu()
	return withPopupLock(ctx, func() error {
		state, err := bar.QueryBar(ctx)
		if err != nil {
			return err
		}
		if !slices.Contains(state.Items, mainIconItemName) {
			return nil
		}
		closed, err := view.closeRequest(ctx, bar, action)
		if err != nil || closed {
			return err
		}
		batches, err := themeMenuBatches(settings.Sketchybar.Theme, settings.Sketchybar.Style.Name)
		if err != nil {
			return err
		}
		batches = append(view.contents(state.Items), view.layout(batches, state.Position)...)
		return view.present(ctx, bar, batches)
	})
}

// CloseThemeMenu hides the picker before a theme change reloads the bar.
func (i MainIconItem) CloseThemeMenu(ctx context.Context, bar sketchybar.API) error {
	return withPopupLock(ctx, func() error {
		state, err := bar.QueryBar(ctx)
		if err != nil || !slices.Contains(state.Items, mainIconItemName) {
			return err
		}
		return bar.Run(ctx, Flatten(themeMenu().close(nil)...))
	})
}

func themeMenuBatches(currentTheme, currentStyle string) (Batches, error) {
	view := themeMenu()
	batches := view.row(nil, "title", popupEntry{value: "Appearance"})
	batches = view.row(batches, "header", popupEntry{key: "Theme", value: currentTheme + "  ·  Style: " + currentStyle})
	type choice struct{ action, name, description string }
	var choices []choice
	for _, theme := range settings.Themes() {
		choices = append(choices, choice{ThemeSelectAction, theme.Name, theme.Description})
	}
	choices = append(choices, choice{})
	for _, style := range settings.Styles() {
		choices = append(choices, choice{StyleSelectAction, style.Name, style.Description})
	}
	for index, entry := range choices {
		name := "row." + strconv.Itoa(index)
		if entry.action == "" {
			batches = view.row(batches, name, popupEntry{key: "Style", value: "Frames and borders"})
			batches = batch(batches, s("--set", mainIconItemName+"."+name,
				"icon.font="+settings.Sketchybar.LabelFont+":Bold:12.0",
				"label.color="+metricTint(settings.Sketchybar.LabelColor, "99")))
			continue
		}
		script, err := args.BuildCommand(ThemeMenuCommand, entry.action, entry.name)
		if err != nil {
			return nil, err
		}
		current := entry.name == currentTheme && entry.action == ThemeSelectAction ||
			entry.name == currentStyle && entry.action == StyleSelectAction
		marker := "   "
		if current {
			marker = themeCurrentMarker + "  "
		}
		batches = view.row(batches, name, popupEntry{key: marker + entry.name, value: entry.description, script: script})
		if current {
			batches = batch(batches, s("--set", mainIconItemName+"."+name, "background.drawing=on"))
		}
	}
	for _, name := range []string{popupPreviousControl, popupNextControl, popupRefreshControl} {
		batches = view.hide(batches, name)
	}
	closeScript, err := args.BuildCommand(ThemeMenuCommand, popupCloseAction)
	if err != nil {
		return nil, err
	}
	batches = view.control(batches, popupCloseAction, icons.Close, closeScript)
	return view.open(batches, closeScript), nil
}

var _ WentsketchyItem = (*MainIconItem)(nil)
