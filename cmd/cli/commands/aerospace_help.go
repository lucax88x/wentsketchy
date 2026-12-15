package commands

import (
	"context"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewAerospaceHelpCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return newMenuCmd(ctx, logger, viper, output, "aerospace-help", "Show the AeroSpace shortcut reference", func(
		ctx context.Context, di *wentsketchy.Wentsketchy,
	) error {
		if !di.Config.Cfg.Enabled("aerospace") {
			return nil
		}
		return di.Config.Items.Aerospace.NativeHelp(ctx)
	})
}
