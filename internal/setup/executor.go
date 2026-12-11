package setup

import (
	"context"
	"log/slog"
	"os"

	"github.com/lucax88x/wentsketchy/cmd/cli/commands"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/spf13/viper"
)

func NewCliExecutor(viper *viper.Viper, console *console.Console) ProgramExecutor {
	return func(ctx context.Context, logger *slog.Logger) error {
		rootCmd := commands.NewRootCmd(ctx, logger, viper, console)

		// Attribute flag and argument errors too, before Cobra invokes its hooks.
		if cmd, _, err := rootCmd.Find(os.Args[1:]); err == nil {
			logging.SetInvocation(logger, cmd.Name())
		}
		return rootCmd.ExecuteContext(ctx)
	}
}
