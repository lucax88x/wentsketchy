package commands

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// menuOpenTimeout bounds a click: collecting rows plus the helper's reply.
const menuOpenTimeout = 8 * time.Second

// openMenu shows a widget's native menu. Without the menu helper the click
// does nothing; the warning says how to install it instead of failing a
// click script nobody sees.
func openMenu(ctx context.Context, di *wentsketchy.Wentsketchy, show func() error) error {
	err := show()
	if errors.Is(err, items.ErrNativeMenuUnavailable) {
		di.Logger.WarnContext(ctx, "menu helper is not running; install it with install.zsh or bun run menu:install",
			"component", "native_menu")
		return nil
	}
	return err
}

type menuHandler func(context.Context, *wentsketchy.Wentsketchy) error

// newMenuCmd builds "<name> toggle", which opens a widget's menu; clicking
// again while it is open closes it.
func newMenuCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
	name, description string, handler menuHandler,
) *cobra.Command {
	return &cobra.Command{
		Use: name + " " + items.MenuToggleAction, Short: description, Args: menuArgs,
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, menuOpenTimeout)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, _ []string, di *wentsketchy.Wentsketchy,
			) error {
				return openMenu(ctx, di, func() error { return handler(ctx, di) })
			})
		},
	}
}

func menuArgs(_ *cobra.Command, argv []string) error {
	if len(argv) == 1 && argv[0] == items.MenuToggleAction {
		return nil
	}
	return errors.New("expected " + items.MenuToggleAction)
}
