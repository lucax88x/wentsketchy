package items

import (
	"context"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const aerospaceHelpName = "aerospace.help"
const helpPageSize = popupPageSize

const helpTitle = "AeroSpace bindings"

// SetHelpEnabled configures the help control before widget initialization.
func (item *AerospaceItem) SetHelpEnabled(enabled bool) {
	item.helpEnabled = enabled
}

func helpScript(action string) (string, error) {
	return args.BuildCommand("aerospace-help", strings.Fields(action)...)
}

func initAerospaceHelp(batches Batches, position sketchybar.Position) (Batches, error) {
	script, err := helpScript("toggle")
	if err != nil {
		return batches, err
	}
	batches = batch(batches, s("--add", "item", aerospaceHelpName, position,
		"--set", aerospaceHelpName, "icon="+icons.Help, "icon.width=20", "label.drawing=off",
		"background.border_width=0", "background.color=0x00000000", "background.drawing=off",
		"icon.background.drawing=off", "icon.background.image.drawing=off",
		"icon.padding_left=6", "icon.padding_right=6", "click_script="+script))
	batches = batch(batches, m(s("--set", aerospaceHelpName), widgetPadding().ToArgs(nil)))
	return newPopup(aerospaceHelpName, helpPageSize).init(batches), nil
}

// Help handles a fresh callback without keeping a binding cache or changing AeroSpace state.
func (item AerospaceItem) Help(ctx context.Context, action string, page int) error {
	if !item.helpEnabled {
		return nil
	}
	closeScript, err := helpScript(popupCloseAction)
	if err != nil {
		return err
	}
	return newPopup(aerospaceHelpName, helpPageSize).load(ctx, item.sketchybar, withPopupLock, popupLoadRequest{
		action: action, title: helpTitle, closeScript: closeScript,
	}, func(ctx context.Context) (Batches, error) { return item.helpBatches(ctx, page) })
}

func (item AerospaceItem) helpBatches(ctx context.Context, page int) (Batches, error) {
	bindings, queryErr := item.aerospace.Bindings(ctx)
	if queryErr != nil {
		item.logger.WarnContext(ctx, "aerospace: could not load help bindings", "operation", "bindings", "error", queryErr)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return helpPage(bindings, page, queryErr)
}

func helpPage(bindings []aerospace.Binding, page int, queryErr error) (Batches, error) {
	rows := make([]popupEntry, 0, len(bindings))
	for _, binding := range bindings {
		rows = append(rows, popupEntry{
			key: binding.Shortcut, value: "[" + binding.Mode + "] " + strings.Join(strings.Fields(binding.Command), " "),
		})
	}
	message := ""
	if len(rows) == 0 {
		message = "No AeroSpace bindings configured"
	}
	if queryErr != nil {
		message = "Could not load bindings — close and reopen to retry"
	}
	return newPopup(aerospaceHelpName, helpPageSize).page(popupPage{
		title: helpTitle, message: message, entries: rows, index: page,
		header: popupEntry{key: "Shortcut", value: "Mode / command"},
		action: func(action string, page int) (string, error) {
			if action == popupPageAction {
				return helpScript("page " + strconv.Itoa(page))
			}
			return helpScript(action)
		},
	})
}
