package commands

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// NewHerdrPopupCmd keeps its name, so click scripts stay stable; it now opens
// a native menu for an agent, the overflow list, or a status group.
func NewHerdrPopupCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use:   "herdr-popup " + strings.Join(items.HerdrMenuActions, "|") + " <address-page-or-group>",
		Short: "Show Herdr agent details, status groups, or overflow",
		Args: func(cmd *cobra.Command, argv []string) error {
			if err := cobra.ExactArgs(2)(cmd, argv); err != nil {
				return err
			}
			if slices.Contains(items.HerdrMenuActions, argv[0]) && argv[1] != "" {
				return nil
			}
			return errors.New("expected " + strings.Join(items.HerdrMenuActions, ", ") + " and a target")
		},
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, menuOpenTimeout)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				if !di.Config.Cfg.Enabled("herdr") {
					return nil
				}
				return openMenu(ctx, di, func() error {
					return di.Config.Items.Herdr.NativePopup(ctx, argv[0], argv[1])
				})
			})
		},
	}
}
