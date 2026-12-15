package items

import (
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

func Bar(batches Batches, topmost sketchybar.Topmost) (Batches, error) {
	bar := sketchybar.BarOptions{
		Position: "top",
		Height:   settings.Sketchybar.BarHeight,
		Margin:   settings.Sketchybar.BarMargin,
		Border: sketchybar.BorderOptions{
			Width: settings.Sketchybar.BarBorderWidth,
			Color: settings.Sketchybar.BarBorderColor,
		},
		CornerRadius: settings.Sketchybar.BarCornerRadius,
		BlurRadius:   settings.Sketchybar.BarBlurRadius,
		YOffset:      pointer(-40),
		Padding: sketchybar.PaddingOptions{
			Right: pointer(8),
			Left:  pointer(8),
		},
		Topmost:       topmost,
		Sticky:        "on",
		Shadow:        drawingOff,
		FontSmoothing: "on",
		Color: sketchybar.ColorOptions{
			Color: settings.Sketchybar.BarBackgroundColor,
		},
	}

	batches = batch(batches, m(s("--bar"), bar.ToArgs()))

	return batches, nil
}

func ShowBar(batches Batches) (Batches, error) {
	bar := sketchybar.BarOptions{
		YOffset: settings.Sketchybar.BarYOffset,
	}

	batches = batch(batches, m(s(
		"--animate",
		sketchybar.AnimationTanh,
		settings.Sketchybar.BarTransitionTime,
		"--bar",
	), bar.ToArgs()))

	return batches, nil
}
