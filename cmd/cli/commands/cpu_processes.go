package commands

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewCPUProcessesCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	cmd := newPagedPopupCmd(ctx, logger, viper, output, "cpu-processes", "Show all processes ordered by CPU usage", func(
		ctx context.Context, di *wentsketchy.Wentsketchy, action string, page int,
	) error {
		if !di.Config.Cfg.Enabled("cpu") {
			return nil
		}
		if tryNativeMenu(ctx, di, action, func() error {
			return di.Config.Items.CPU.NativeProcesses(ctx, di.Sketchybar)
		}) {
			return nil
		}
		return di.Config.Items.CPU.Processes(ctx, di.Sketchybar, action, page)
	})
	// "items" prints the native menu's rows; the menu helper runs it to refresh.
	pagedArgs, pagedRun := cmd.Args, cmd.RunE
	cmd.Use += "|" + items.CPUProcessItemsAction
	cmd.Args = func(cmd *cobra.Command, argv []string) error {
		if len(argv) == 1 && argv[0] == items.CPUProcessItemsAction {
			return nil
		}
		return pagedArgs(cmd, argv)
	}
	cmd.RunE = func(cmd *cobra.Command, argv []string) error {
		if argv[0] != items.CPUProcessItemsAction {
			return pagedRun(cmd, argv)
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return runner.RunCmdE(ctx, logger, viper, output, argv, func(
			ctx context.Context, output *console.Console, _ []string, di *wentsketchy.Wentsketchy,
		) error {
			entries, err := di.Config.Items.CPU.NativeProcessItems(ctx)
			if err != nil {
				return err
			}
			return json.NewEncoder(output.Stdout).Encode(entries)
		})
	}
	return cmd
}
