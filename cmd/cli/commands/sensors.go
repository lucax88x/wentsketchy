package commands

import (
	"context"
	"log/slog"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewSensorsMenuCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
) *cobra.Command {
	return &cobra.Command{
		Use: items.SensorsMenuCommand, Short: "Open the TG Pro popup", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, _ []string, di *wentsketchy.Wentsketchy,
			) error {
				if !di.Config.Cfg.Enabled("sensors") {
					return nil
				}
				return di.Config.Items.Sensors.NativeMenu(ctx)
			})
		},
	}
}
