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
	return newPagedPopupCmd(ctx, logger, viper, output, "aerospace-help", "Show the AeroSpace shortcut reference popup", func(
		ctx context.Context, di *wentsketchy.Wentsketchy, action string, page int,
	) error {
		if !di.Config.Cfg.Enabled("aerospace") {
			return nil
		}
		if tryNativeMenu(ctx, di, action, func() error {
			return di.Config.Items.Aerospace.NativeHelp(ctx)
		}) {
			return nil
		}
		return di.Config.Items.Aerospace.Help(ctx, action, page)
	})
}
