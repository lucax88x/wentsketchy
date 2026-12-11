package commands

import (
	"context"
	"log/slog"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewWiFiMenuCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use: "wifi-menu", Short: "Open the native macOS Wi-Fi chooser", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, _ []string, di *wentsketchy.Wentsketchy,
			) error {
				if !di.Config.Cfg.Enabled("wifi") {
					return nil
				}
				return di.Config.Items.WiFi.NativeMenu(ctx, di.Sketchybar)
			})
		},
	}
}

func NewWiFiDetailsCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return newPagedPopupCmd(ctx, logger, viper, output, "wifi-details", "Show Wi-Fi connection details", func(
		ctx context.Context, di *wentsketchy.Wentsketchy, action string, _ int,
	) error {
		if !di.Config.Cfg.Enabled("wifi") {
			return nil
		}
		return di.Config.Items.WiFi.Details(ctx, di.Sketchybar, action)
	})
}
