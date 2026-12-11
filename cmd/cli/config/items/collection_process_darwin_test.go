//go:build darwin

//nolint:testpackage // Verify actual helper processes are reaped when collection stops.
package items

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestIntegrationCollectorProcessCleanup(t *testing.T) {
	for _, name := range []string{batteryItemName, cpuItemPercentName, sensorsItemFansName, "battery timeout"} {
		t.Run(name, func(t *testing.T) {
			logger := testutils.CreateTestLogger()
			pidFile := filepath.Join(t.TempDir(), "helper.pid")
			commandRunner := command.NewCommand(logger)
			runner := widgetRunnerFunc(func(ctx context.Context, _ string, _ ...string) (string, error) {
				return commandRunner.Run(ctx, "/bin/sh", "-c", `echo $$ > "$1"; exec /bin/sleep 60`, "collector-test", pidFile)
			})
			var item WentsketchyItem
			itemName := name
			switch name {
			case cpuItemPercentName:
				item = NewCPUItem(logger, runner)
			case sensorsItemFansName:
				item = NewSensorsItem(logger, runner)
			default:
				item = NewBatteryItem(logger, runner)
				itemName = batteryItemName
			}
			deadline := 500 * time.Millisecond
			if name == "battery timeout" {
				deadline = 8 * time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			defer cancel()
			start := time.Now()
			batches, err := item.Update(ctx, nil, "", &args.In{Name: itemName, Event: "routine"})
			if name == "battery timeout" {
				require.NoError(t, err)
				require.NoError(t, ctx.Err(), "the collection timeout must precede the caller deadline")
				require.Contains(t, widgetSettings(t, batches, batteryItemName), "label=N/A")
				require.Less(t, time.Since(start), 5*time.Second)
			} else {
				require.ErrorIs(t, err, context.DeadlineExceeded)
				require.Empty(t, batches)
			}
			data, err := os.ReadFile(pidFile)
			require.NoError(t, err)
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			require.NoError(t, err)
			require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "collector helper must be reaped before Update returns")
		})
	}
}
