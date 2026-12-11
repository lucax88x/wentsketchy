package items

import (
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// withFrameGeometry applies shared geometry without changing a frame's colors or layout.
func withFrameGeometry(background sketchybar.BackgroundOptions) sketchybar.BackgroundOptions {
	background.Border.Width = settings.Sketchybar.ItemBorderWidth
	background.CornerRadius = settings.Sketchybar.ItemRadius
	return background
}
