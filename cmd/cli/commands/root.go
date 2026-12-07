package commands

import (
	"context"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewRootCmd(
	ctx context.Context,
	logger *slog.Logger,
	viper *viper.Viper,
	output *console.Console,
) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:          "cli",
		SilenceUsage: true,
	}

	rootCmd.SetOut(output.Stdout)
	rootCmd.SetErr(output.Stderr)

	configureRootCmdFlags(viper, rootCmd)

	rootCmd.AddCommand(NewStartCmd(ctx, logger, viper, output))

	rootCmd.AddCommand(&cobra.Command{Use: "update", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, argv []string) error {
		return runner.RunCmdE(ctx, logger, viper, output, argv, func(ctx context.Context, _ *console.Console, _ []string, di *wentsketchy.Wentsketchy) error {
			return di.Config.Update(ctx, args.FromEnvironment())
		})
	}})
	return rootCmd
}

func configureRootCmdFlags(viper *viper.Viper, rootCmd *cobra.Command) {
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "Display more verbose output in console output. (default: false)")
	rootCmd.PersistentFlags().BoolP("debug", "d", false, "Display debugging output in the console. (default: false)")

	_ = viper.BindPFlag("verbose", rootCmd.PersistentFlags().Lookup("verbose"))
	_ = viper.BindPFlag("debug", rootCmd.PersistentFlags().Lookup("debug"))
}
