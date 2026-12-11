package items

import (
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// Each visible frame owns one gap on its physical right, avoiding doubled gaps
// when single-item widgets sit next to groups with explicit spacers.
func widgetPadding() sketchybar.PaddingOptions {
	return sketchybar.PaddingOptions{Left: pointer(0), Right: settings.Sketchybar.ItemSpacing}
}

func rightToLeft(position sketchybar.Position) bool {
	return position == sketchybar.PositionRight || position == sketchybar.PositionLeftNotch
}

func widgetSpacerOptions() sketchybar.ItemOptions {
	return sketchybar.ItemOptions{
		Display: displayActive, Width: settings.Sketchybar.ItemSpacing, Updates: drawingOff,
		Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
		Icon:    sketchybar.ItemIconOptions{Drawing: drawingOff}, Label: sketchybar.ItemLabelOptions{Drawing: drawingOff},
		Background: sketchybar.BackgroundOptions{Drawing: drawingOff},
	}
}

func initWidgetSpacer(batches Batches, name string, position sketchybar.Position, drawing string) Batches {
	options := widgetSpacerOptions()
	options.Drawing = drawing
	batches = batch(batches, s("--add", "item", name, position))
	return batch(batches, m(s("--set", name), options.ToArgs()))
}
