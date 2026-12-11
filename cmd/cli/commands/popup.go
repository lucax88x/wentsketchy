package commands

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type pagedPopupHandler func(context.Context, *wentsketchy.Wentsketchy, string, int) error

func newPagedPopupCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
	name, description string, handler pagedPopupHandler,
) *cobra.Command {
	return &cobra.Command{
		Use: name + " toggle|close|page [index]", Short: description, Args: pagedPopupArgs,
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				page := 0
				if len(argv) == 2 {
					page, _ = strconv.Atoi(argv[1])
				}
				return handler(ctx, di, argv[0], page)
			})
		},
	}
}

func pagedPopupArgs(_ *cobra.Command, argv []string) error {
	if len(argv) == 1 && (argv[0] == "toggle" || argv[0] == "close") {
		return nil
	}
	if len(argv) == 2 && argv[0] == "page" {
		if _, err := strconv.Atoi(argv[1]); err == nil {
			return nil
		}
	}
	return errors.New("expected toggle, close, or page <integer>")
}
