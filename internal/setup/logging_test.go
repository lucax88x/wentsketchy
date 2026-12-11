//nolint:testpackage // Verify bootstrap destinations and Cobra invocation metadata.
package setup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/commands"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestUnitDebugConsoleLoggingRequiresFlag(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "debug"}[debug], func(t *testing.T) {
			config := viper.New()
			var terminal bytes.Buffer
			path := filepath.Join(t.TempDir(), "log")
			logger := logging.New(&terminal, logLevel{config: config}, path)
			root := commands.NewRootCmd(t.Context(), logger, config, &console.Console{Stdout: io.Discard, Stderr: io.Discard})
			root.Run = func(_ *cobra.Command, _ []string) {
				logger.DebugContext(t.Context(), "detailed timing")
				logger.InfoContext(t.Context(), "lifecycle event")
			}
			args := []string{}
			if debug {
				args = append(args, "--debug")
			}
			root.SetArgs(args)
			require.NoError(t, root.Execute())
			require.Equal(t, debug, strings.Contains(terminal.String(), "detailed timing"))
			require.Contains(t, terminal.String(), "lifecycle event")
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Contains(t, string(data), "detailed timing")
		})
	}
}

func TestUnitReturnedErrorReportedOnceWithCallbackAttribution(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NAME", "cpu.percent")
	t.Setenv("SENDER", "routine")
	result := Run(func(config *viper.Viper, output *console.Console) ProgramExecutor {
		return func(ctx context.Context, logger *slog.Logger) error {
			root := commands.NewRootCmd(ctx, logger, config, output)
			for _, cmd := range root.Commands() {
				if cmd.Name() == "update" {
					cmd.RunE = func(_ *cobra.Command, _ []string) error { return errors.New("fixture failed") }
				}
			}
			root.SetArgs([]string{"update"})
			return root.Execute()
		}
	})
	require.Equal(t, NotOk, result)
	path, err := logging.DefaultPath()
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(data), "fixture failed"))
	require.Contains(t, string(data), `"command":"update"`)
	require.Contains(t, string(data), `"widget":"cpu.percent"`)
	require.Contains(t, string(data), `"event":"routine"`)
	require.Contains(t, string(data), `"outcome":"error"`)
	require.Contains(t, string(data), `"duration_ms":`)
}
