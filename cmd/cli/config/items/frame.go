package items

import (
	"slices"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// withFrameGeometry applies shared geometry without changing a frame's colors or layout.
// Popups use it directly: they keep their outline whatever the widget style.
func withFrameGeometry(background sketchybar.BackgroundOptions) sketchybar.BackgroundOptions {
	background.Border.Width = settings.Sketchybar.ItemBorderWidth
	background.CornerRadius = settings.Sketchybar.ItemRadius
	return background
}

// cardFrame draws a widget's frame in the active style. The frame keeps its
// height so underlines sit at the bottom edge of the card they replace.
func cardFrame(background sketchybar.BackgroundOptions) sketchybar.BackgroundOptions {
	style := settings.Sketchybar.Style
	background = withFrameGeometry(background)
	if !style.Border {
		background.Border.Width = pointer(0)
	}
	if style.Square {
		background.CornerRadius = pointer(0)
	}
	if !style.Fill {
		background.Color.Color = colors.Transparent
	}
	switch {
	case style.Merged:
		// Widgets share the strip; only explicitly colored items (the focused workspace) draw a line.
		background = underline(background, colors.Transparent)
	case style.Underline:
		background = underline(background, settings.Sketchybar.ItemBorderColor)
	}
	return background
}

const underlineThickness = 2

// underline turns a frame into a line along its bottom edge.
func underline(background sketchybar.BackgroundOptions, color string) sketchybar.BackgroundOptions {
	height := *settings.Sketchybar.ItemHeight
	if background.Height != nil {
		height = *background.Height
	}
	background.Height = pointer(underlineThickness)
	background.YOffset = pointer(-height/2 + underlineThickness/2)
	background.CornerRadius = pointer(underlineThickness / 2)
	background.Border.Width = pointer(0)
	background.Color.Color = color
	return background
}

// cardBracketFrame is the frame of a bracket around a multi-item widget. In the
// merged style the strip replaces it.
func cardBracketFrame(background sketchybar.BackgroundOptions) sketchybar.BackgroundOptions {
	if settings.Sketchybar.Style.Merged {
		return sketchybar.BackgroundOptions{Drawing: drawingOff}
	}
	return cardFrame(background)
}

// iconBlockColor picks a widget's block color in the blocks style.
func iconBlockColor(widget string) string {
	palette := settings.Sketchybar.Palette
	switch widget {
	case "sensors":
		return palette.Red
	case "cpu":
		return palette.Orange
	case wifiItemName:
		return palette.Blue
	case bluetoothItemName:
		return palette.Magenta
	case audioItemName:
		return palette.Green
	case dateItemName:
		return palette.Yellow
	default:
		return settings.Sketchybar.AccentColor
	}
}

// iconBlock puts an icon on a solid block spanning the card height, when the style asks for it.
func iconBlock(icon sketchybar.ItemIconOptions, widget string, height int) sketchybar.ItemIconOptions {
	if !settings.Sketchybar.Style.IconBlocks {
		return icon
	}
	icon.Background = sketchybar.BackgroundOptions{
		Drawing: "on", Height: pointer(height), CornerRadius: pointer(0), YOffset: pointer(0),
		Color:  sketchybar.ColorOptions{Color: iconBlockColor(widget)},
		Border: sketchybar.BorderOptions{Width: pointer(0)},
	}
	icon.Color.Color = settings.Sketchybar.OnAccentColor
	return icon
}

// iconGap is the space between a card's icon and its text; icon blocks need room on both sides.
func iconGap() int {
	if settings.Sketchybar.Style.IconBlocks {
		return iconCardPadding
	}
	return 4
}

// cardIconColor maps a widget's icon state color onto its icon block, keeping dimmed states dim.
func cardIconColor(color string) string {
	if !settings.Sketchybar.Style.IconBlocks {
		return color
	}
	if color == settings.Sketchybar.IconColor {
		return settings.Sketchybar.OnAccentColor
	}
	return metricTint(settings.Sketchybar.OnAccentColor, "80")
}

const addCommand = "--add"

// AddedItems lists the bar items a batch adds at a position, in order.
func AddedItems(batches Batches, position sketchybar.Position) []string {
	var names []string
	for _, command := range batches {
		for index := 0; index+3 < len(command); index++ {
			if command[index] != addCommand || command[index+3] != position {
				continue
			}
			switch command[index+1] {
			case "item", "graph", "alias":
				if !slices.Contains(names, command[index+2]) {
					names = append(names, command[index+2])
				}
			}
		}
	}
	return names
}

// MergedStrip draws one rounded strip behind the given items in the merged style.
func MergedStrip(batches Batches, position sketchybar.Position, members []string) Batches {
	if !settings.Sketchybar.Style.Merged || len(members) == 0 {
		return batches
	}
	name := "style.strip." + position
	strip := sketchybar.BracketOptions{Background: sketchybar.BackgroundOptions{
		Drawing: "on", Height: pointer(*settings.Sketchybar.ItemHeight + 6), YOffset: pointer(0),
		CornerRadius: pointer(*settings.Sketchybar.ItemRadius + 3),
		Color:        sketchybar.ColorOptions{Color: settings.Sketchybar.StripColor},
		Border: sketchybar.BorderOptions{
			Width: settings.Sketchybar.ItemBorderWidth, Color: settings.Sketchybar.ItemBorderColor,
		},
	}}
	batches = batch(batches, m(s("--add", "bracket", name), members))
	return batch(batches, m(s("--set", name), strip.ToArgs()))
}
