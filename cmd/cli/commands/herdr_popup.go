package commands

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewHerdrPopupCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use:   "herdr-popup <action> <address-or-page-or-group>",
		Short: "Show Herdr agent details, status groups, or overflow",
		Args: func(cmd *cobra.Command, argv []string) error {
			if err := cobra.ExactArgs(2)(cmd, argv); err != nil {
				return err
			}
			switch argv[0] {
			case "toggle", "details", "close", "toggle-group", "group", "group-details":
				if argv[1] != "" {
					return nil
				}
			case "list", "toggle-list":
				if _, err := strconv.Atoi(argv[1]); err == nil {
					return nil
				}
			}
			return errors.New("expected toggle/details/close <address> or list/toggle-list <page>")
		},
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				if !di.Config.Cfg.Enabled("herdr") {
					return nil
				}
				action := argv[0]
				if items.IsHerdrToggle(action) {
					action = nativeToggleAction
				}
				if tryNativeMenu(ctx, di, action, func() error {
					return di.Config.Items.Herdr.NativePopup(ctx, argv[0], argv[1])
				}) {
					return nil
				}
				return di.Config.Items.Herdr.Popup(ctx, argv[0], argv[1])
			})
		},
	}
}
