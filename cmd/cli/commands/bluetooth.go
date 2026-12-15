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

func NewBluetoothMenuCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
) *cobra.Command {
	return newMenuExtraCmd(ctx, logger, viper, output, "bluetooth-menu", "Bluetooth", "bluetooth",
		func(ctx context.Context, di *wentsketchy.Wentsketchy) error {
			return di.Config.Items.Bluetooth.NativeMenu(ctx)
		})
}

func NewAudioMenuCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
) *cobra.Command {
	return newMenuExtraCmd(ctx, logger, viper, output, "audio-menu", "Sound", "audio",
		func(ctx context.Context, di *wentsketchy.Wentsketchy) error {
			return di.Config.Items.Audio.NativeMenu(ctx)
		})
}

// newMenuExtraCmd opens a native macOS menu bar menu on behalf of an enabled widget.
func newMenuExtraCmd(
	ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console,
	use, title, widget string, open func(context.Context, *wentsketchy.Wentsketchy) error,
) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: "Open the native macOS " + title + " menu", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, _ []string, di *wentsketchy.Wentsketchy,
			) error {
				if !di.Config.Cfg.Enabled(widget) {
					return nil
				}
				return open(ctx, di)
			})
		},
	}
}
