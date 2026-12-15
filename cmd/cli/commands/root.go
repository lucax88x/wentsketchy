package commands

import (
	"context"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"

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
		Use:           "cli",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, argv []string) {
			var attrs []slog.Attr
			if cmd.Name() == "update" {
				input := args.FromEnvironment()
				attrs = append(attrs, slog.String("widget", input.Name), slog.String("event", input.Event))
			} else if len(argv) > 0 {
				attrs = append(attrs, slog.String("action", argv[0]))
			}
			switch cmd.Name() {
			case "cpu-processes":
				attrs = append(attrs, slog.String("widget", "cpu"))
			case "aerospace-help":
				attrs = append(attrs, slog.String("widget", "aerospace"))
			case "date-calendar":
				attrs = append(attrs, slog.String("widget", "date"))
			case "herdr-popup":
				attrs = append(attrs, slog.String("widget", "herdr"))
			case "wifi-menu", "wifi-details":
				attrs = append(attrs, slog.String("widget", "wifi"))
			case "bluetooth-menu":
				attrs = append(attrs, slog.String("widget", "bluetooth"))
			case "audio-menu":
				attrs = append(attrs, slog.String("widget", "audio"))
			case "theme-menu":
				attrs = append(attrs, slog.String("widget", "main_icon"))
			case "vpn-menu":
				attrs = append(attrs, slog.String("widget", "vpn"))
			}
			logging.SetInvocation(logger, cmd.Name(), attrs...)
		},
	}

	rootCmd.SetOut(output.Stdout)
	rootCmd.SetErr(output.Stderr)

	configureRootCmdFlags(viper, rootCmd)

	rootCmd.AddCommand(NewStartCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewAerospaceHelpCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewCPUProcessesCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewDateCalendarCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewHerdrPopupCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewWiFiMenuCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewWiFiDetailsCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewBluetoothMenuCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewAudioMenuCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewVPNMenuCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewSensorsMenuCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewThemeMenuCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewThemeCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewStyleCmd(ctx, logger, viper, output))
	rootCmd.AddCommand(NewVersionCmd(output))
	rootCmd.AddCommand(NewConfigCmd(output))
	rootCmd.AddCommand(NewCatalogCmd(output))

	rootCmd.AddCommand(&cobra.Command{Use: "update", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, argv []string) error {
		return runner.RunCmdE(ctx, logger, viper, output, argv, func(
			ctx context.Context, _ *console.Console, _ []string, di *wentsketchy.Wentsketchy,
		) error {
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
