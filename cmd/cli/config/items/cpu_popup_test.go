//nolint:testpackage // Verify the process snapshot and shared pager through an in-memory bar.
package items

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type processPopupBar struct {
	sketchybar.API
	props      map[string]map[string]string
	visibleErr error
}

func (bar *processPopupBar) PopupWatchScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*processPopupBar) ItemBounds(context.Context, string) ([]popupwatch.Rect, error) {
	return nil, nil
}

func (bar *processPopupBar) PopupVisible(_ context.Context, name string) (bool, error) {
	return bar.props[name]["popup.drawing"] == "on", bar.visibleErr
}

func (bar *processPopupBar) PopupToken(_ context.Context, name string) (string, error) {
	return strings.TrimPrefix(bar.props[name+".body"]["script"], ": "), nil
}

func (bar *processPopupBar) QueryBar(context.Context) (query.Bar, error) {
	var names []string
	for name := range bar.props {
		names = append(names, name)
	}
	return query.Bar{Items: names}, nil
}

func (bar *processPopupBar) Run(_ context.Context, argv []string) error {
	for index := 0; index < len(argv); {
		if argv[index] == "--add" {
			name := argv[index+2]
			if bar.props[name] != nil {
				return fmt.Errorf("duplicate item: %s", name)
			}
			bar.props[name] = make(map[string]string)
			index += 4
			continue
		}
		if argv[index] != "--set" {
			return fmt.Errorf("unexpected command: %s", argv[index])
		}
		name := argv[index+1]
		if bar.props[name] == nil {
			bar.props[name] = make(map[string]string)
		}
		index += 2
		for index < len(argv) && !strings.HasPrefix(argv[index], "--") {
			key, value, ok := strings.Cut(argv[index], "=")
			if !ok {
				return fmt.Errorf("invalid property: %s", argv[index])
			}
			bar.props[name][key] = value
			index++
		}
	}
	return nil
}

func TestUnitAllProcesses(t *testing.T) {
	input := "PID CPU MEM NAME\n5 123.4 2.5 Busy  App\n3 0 0 日本語アプリ\n2 123.4 4.5 tie\n0 0 0 kernel_task"
	processes, err := parseProcesses(input)
	require.NoError(t, err)
	require.Len(t, processes, 4)
	require.Equal(t, []int{2, 5, 0, 3}, []int{processes[0].pid, processes[1].pid, processes[2].pid, processes[3].pid})
	require.Equal(t, "Busy  App", processes[1].name)
	require.InDelta(t, 2.5, processes[1].memory, .001)
	require.Equal(t, "日本語アプリ", processes[3].name)
	processes, err = parseProcesses("1 NaN 0 bad\n2 +Inf 0 bad\n3 1 NaN bad\n4 1 -1 bad\nbad\n5 1 0 ok")
	require.NoError(t, err)
	require.Len(t, processes, 1)
	_, err = parseProcesses(strings.Repeat("x", 70_000))
	require.Error(t, err)
}

func TestUnitCPUProcessPopupPaginationAndRecovery(t *testing.T) {
	logger := testutils.CreateTestLogger()
	var output strings.Builder
	for index := range 32 {
		fmt.Fprintf(&output, "%d %.1f 1.5 Process %d\n", index, float64(100-index), index)
	}
	snapshot := output.String()
	var queryErr error
	calls := 0
	item := NewCPUItem(logger, widgetRunnerFunc(func(ctx context.Context, name string, argv ...string) (string, error) {
		calls++
		require.Equal(t, "ps", name)
		require.Equal(t, []string{"-A", "-r", "-c", "-o", "pid=,%cpu=,%mem=,comm="}, argv)
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.InDelta(t, 3, time.Until(deadline).Seconds(), .1)
		return snapshot, queryErr
	}))
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	require.NoError(t, item.Processes(t.Context(), bar, "toggle", 0))
	require.Equal(t, "on", bar.props[cpuItemPercentName]["popup.drawing"])
	require.Equal(t, "on", bar.props[cpuItemPercentName+".dismiss"]["updates"])
	require.Contains(t, bar.props[cpuItemPercentName+".dismiss"]["script"], bar.props[cpuItemPercentName+".close"]["click_script"])
	require.Contains(t, bar.props[cpuItemPercentName+".title"]["label"], "32")
	require.Contains(t, bar.props[cpuItemPercentName+".title"]["label"], "1/3")
	require.Equal(t, "Process 0", bar.props[cpuItemPercentName+".row.0"]["label"])
	require.Empty(t, bar.props[cpuItemPercentName+".row.0"]["click_script"])
	require.Equal(t, "off", bar.props[cpuItemPercentName+".previous"]["drawing"])
	require.Equal(t, "on", bar.props[cpuItemPercentName+".next"]["drawing"])
	require.Equal(t, "on", bar.props[cpuItemPercentName+".refresh"]["drawing"])
	require.NoError(t, item.Processes(t.Context(), bar, "page", 999))
	require.Equal(t, "Process 30", bar.props[cpuItemPercentName+".row.0"]["label"])
	require.Equal(t, "off", bar.props[cpuItemPercentName+".row.2"]["drawing"])
	require.Empty(t, bar.props[cpuItemPercentName+".row.2"]["label"])
	require.Empty(t, bar.props[cpuItemPercentName+".row.2"]["click_script"])
	require.Equal(t, "off", bar.props[cpuItemPercentName+".next"]["drawing"])
	// A new callback sees a changed process list and clamps the requested page.
	snapshot = "7 0 0 Last Process"
	require.NoError(t, item.Processes(t.Context(), bar, "page", 2))
	require.Contains(t, bar.props[cpuItemPercentName+".title"]["label"], "1/1")
	require.Equal(t, "Last Process", bar.props[cpuItemPercentName+".row.0"]["label"])
	queryErr = errors.New("ps unavailable")
	require.NoError(t, item.Processes(t.Context(), bar, "page", 0))
	require.Contains(t, bar.props[cpuItemPercentName+".title"]["label"], "Processes")
	require.Contains(t, bar.props[cpuItemPercentName+".header"]["label"], "Could not load")
	require.Equal(t, "on", bar.props[cpuItemPercentName+".header"]["drawing"])
	require.Equal(t, "off", bar.props[cpuItemPercentName+".row.0"]["drawing"])
	require.Empty(t, bar.props[cpuItemPercentName+".row.0"]["label"])
	require.Equal(t, "on", bar.props[cpuItemPercentName+".refresh"]["drawing"])
	queryErr = nil
	snapshot = ""
	require.NoError(t, item.Processes(t.Context(), bar, "page", 0))
	require.Contains(t, bar.props[cpuItemPercentName+".header"]["label"], "No processes")
	before := calls
	require.NoError(t, item.Processes(t.Context(), bar, "toggle", 0))
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
	require.NoError(t, item.Processes(t.Context(), bar, "close", 0))
	require.Equal(t, "off", bar.props[cpuItemPercentName+".dismiss"]["updates"])
	require.Empty(t, bar.props[cpuItemPercentName+".dismiss"]["script"])
	require.Equal(t, before, calls, "closing must not collect process data")
	bar.visibleErr = errors.New("bar unavailable")
	require.Error(t, item.Processes(t.Context(), bar, "toggle", 0))
	require.Equal(t, before, calls)
}

func TestUnitCPUProcessPopupCancellationAndConcurrentToggles(t *testing.T) {
	logger := testutils.CreateTestLogger()
	item := NewCPUItem(logger, widgetRunnerFunc(func(context.Context, string, ...string) (string, error) { return "1 1 1 app", nil }))
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	results := make(chan error, 8)
	for range 8 {
		go func() { results <- item.Processes(t.Context(), bar, "toggle", 0) }()
	}
	for range 8 {
		require.NoError(t, <-results)
	}
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
	item = NewCPUItem(logger, widgetRunnerFunc(func(ctx context.Context, _ string, _ ...string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, item.Processes(ctx, bar, "page", 0), context.DeadlineExceeded)
	require.Equal(t, "off", bar.props[cpuItemPercentName]["popup.drawing"])
}

func TestUnitCPUProcessPopupClickTargets(t *testing.T) {
	item := NewCPUItem(testutils.CreateTestLogger(), nil)
	batches, err := item.Init(t.Context(), "right", nil)
	require.NoError(t, err)
	for _, name := range []string{cpuItemPercentName, cpuItemTopName, cpuItemUserName, cpuItemSysName} {
		found := slices.ContainsFunc(batches, func(row []string) bool {
			return len(row) == 3 && row[0] == "--set" && row[1] == name && strings.Contains(row[2], "cpu-processes")
		})
		require.True(t, found, name)
	}
	require.NotContains(t, Flatten(batches...), "cpu.percent.row.14")
}

func TestUnitCPUProcessSkeletonPrecedesDiscovery(t *testing.T) {
	bar := &processPopupBar{props: make(map[string]map[string]string)}
	item := NewCPUItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(context.Context, string, ...string) (string, error) {
		require.Equal(t, "on", bar.props[cpuItemPercentName]["popup.drawing"])
		require.Equal(t, "Loading…", bar.props[cpuItemPercentName+".header"]["label"])
		require.Contains(t, bar.props[cpuItemPercentName+".row.0"]["label"], "━")
		return "123 1 1 Ready", nil
	}))
	require.NoError(t, item.Processes(t.Context(), bar, "toggle", 0))
	require.Equal(t, "Ready", bar.props[cpuItemPercentName+".row.0"]["label"])
	require.Equal(t, "SF Mono:Regular:11.0", bar.props[cpuItemPercentName+".row.0"]["icon.font"])
	require.Equal(t, "off", bar.props[cpuItemPercentName+".row.1"]["drawing"])
	require.Empty(t, bar.props[cpuItemPercentName+".body"]["script"])
}
