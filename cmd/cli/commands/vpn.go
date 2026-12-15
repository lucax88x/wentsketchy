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

func NewVPNMenuCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
) *cobra.Command {
	return &cobra.Command{
		Use: "vpn-menu <globalprotect|forti>", Short: "Open a VPN client's native menu", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				if !di.Config.Cfg.Enabled("vpn") {
					return nil
				}
				return di.Config.Items.VPN.NativeMenu(ctx, argv[0])
			})
		},
	}
}
