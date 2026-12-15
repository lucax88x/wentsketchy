//nolint:testpackage // Exercise parser and injected collection results.
package items

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/cpustats"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitTopProcess(t *testing.T) {
	out := "invalid\n  1 NaN broken\n 2 -3 broken\n 3 +Inf broken\n 9 0 idle\n 10 180.5 My  Busy App"
	got, err := parseTopProcess(out)
	require.NoError(t, err)
	require.Equal(t, &process{pid: 10, cpu: 180.5, name: "My  Busy App"}, got)
	got, err = parseTopProcess("1 0 idle")
	require.NoError(t, err)
	require.Zero(t, got.cpu)
	for _, out := range []string{"", "bad", "1 2", "bad 2 name", "1 NaN name", strings.Repeat("x", 70_000)} {
		_, err := parseTopProcess(out)
		require.Error(t, err)
	}
	got, err = parseTopProcess("1 1 low\n2 2 high\n3 0 idle\n")
	require.NoError(t, err)
	require.Equal(t, "high", got.name)
	name := truncateString("日本語のプロセス名です", 8)
	require.True(t, utf8.ValidString(name))
	require.Equal(t, "日本語のプロセス…", name)
	require.Equal(t, "short", truncateString("short", 8))
}

func TestUnitCPUUpdatePartialFailures(t *testing.T) {
	for _, tc := range []struct {
		name                string
		processFailure      bool
		load                cpustats.Load
		loadError           error
		topLabel, loadLabel string
		pushes              int
	}{
		{"valid", false, cpustats.Load{User: 30, System: 20, Idle: 50}, nil, "Busy App · 180%", "50%", 2},
		{"process failed", true, cpustats.Load{Idle: 100}, nil, "N/A", "0%", 2},
		{"load failed", false, cpustats.Load{}, errors.New("sample failed"), "Busy App · 180%", "N/A", 0},
		{"invalid load", false, cpustats.Load{User: math.NaN()}, nil, "Busy App · 180%", "N/A", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := NewCPUItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
				ctx context.Context, name string, argv ...string,
			) (string, error) {
				require.Equal(t, "ps", name)
				require.Equal(t, []string{"-A", "-r", "-c", "-o", "pid=,%cpu=,comm="}, argv)
				_, ok := ctx.Deadline()
				require.True(t, ok)
				if tc.processFailure {
					return "", errors.New("ps failed")
				}
				return "5 180.5 Busy App", nil
			}))
			item.readLoad = func(_ context.Context, _ command.Runner) (cpustats.Load, error) { return tc.load, tc.loadError }
			batches, err := item.Update(t.Context(), nil, "", &args.In{Name: cpuItemPercentName, Event: "routine"})
			require.NoError(t, err)
			require.Contains(t, widgetSettings(t, batches, cpuItemTopName), "label="+tc.topLabel)
			require.Contains(t, widgetSettings(t, batches, cpuItemPercentName), "label="+tc.loadLabel)
			pushes := 0
			for _, row := range batches {
				if row[0] == "--push" {
					pushes++
					require.NotContains(t, row[2], "NaN")
				}
			}
			require.Equal(t, tc.pushes, pushes)
		})
	}
}

func TestUnitCPUProcessQueryOverlapsSample(t *testing.T) {
	started := make(chan struct{})
	queried := make(chan struct{})
	item := NewCPUItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(ctx context.Context, _ string, _ ...string) (string, error) {
		select {
		case <-started:
			close(queried)
			return "1 0 idle", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}))
	item.readLoad = func(ctx context.Context, _ command.Runner) (cpustats.Load, error) {
		close(started)
		select {
		case <-queried:
			return cpustats.Load{Idle: 100}, nil
		case <-ctx.Done():
			return cpustats.Load{}, ctx.Err()
		}
	}
	batches, err := item.Update(t.Context(), nil, "", &args.In{Name: cpuItemPercentName, Event: "display_change"})
	require.NoError(t, err)
	require.Equal(t, []string{"label=", "label=0%"}, widgetSettings(t, batches, cpuItemPercentName))
	require.Equal(t, []string{"label=", "label=idle · 0%"}, widgetSettings(t, batches, cpuItemTopName))
}
