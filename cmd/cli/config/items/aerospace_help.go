package items

import (
	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const aerospaceHelpName = "aerospace.help"

const helpTitle = "AeroSpace bindings"

// SetHelpEnabled configures the help control before widget initialization.
func (item *AerospaceItem) SetHelpEnabled(enabled bool) {
	item.helpEnabled = enabled
}

func initAerospaceHelp(batches Batches, position sketchybar.Position) (Batches, error) {
	script, err := args.BuildCommand("aerospace-help", menuToggleAction)
	if err != nil {
		return batches, err
	}
	batches = batch(batches, s("--add", "item", aerospaceHelpName, position,
		"--set", aerospaceHelpName, "icon="+icons.Help, "icon.width=20", "label.drawing=off",
		"background.border_width=0", "background.color=0x00000000", "background.drawing=off",
		"icon.background.drawing=off", "icon.background.image.drawing=off",
		"icon.padding_left=6", "icon.padding_right=6", "click_script="+script))
	return batch(batches, m(s("--set", aerospaceHelpName), widgetPadding().ToArgs(nil))), nil
}
