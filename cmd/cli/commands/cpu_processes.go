package commands

import (
	"context"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewCPUProcessesCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return newPagedPopupCmd(ctx, logger, viper, output, "cpu-processes", "Show all processes ordered by CPU usage", func(
		ctx context.Context, di *wentsketchy.Wentsketchy, action string, page int,
	) error {
		if !di.Config.Cfg.Enabled("cpu") {
			return nil
		}
		return di.Config.Items.CPU.Processes(ctx, di.Sketchybar, action, page)
	})
}
