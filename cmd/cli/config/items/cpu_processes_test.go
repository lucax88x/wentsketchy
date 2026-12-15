//nolint:testpackage // Verify the process snapshot behind the native menu.
package items

import (
	"slices"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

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

func TestUnitCPUProcessMenuClickTargets(t *testing.T) {
	item := NewCPUItem(testutils.CreateTestLogger(), nil)
	batches, err := item.Init(t.Context(), "right", nil)
	require.NoError(t, err)
	for _, name := range []string{cpuItemPercentName, cpuItemTopName, cpuItemUserName, cpuItemSysName} {
		found := slices.ContainsFunc(batches, func(row []string) bool {
			return len(row) == 3 && row[0] == "--set" && row[1] == name &&
				strings.Contains(row[2], "cpu-processes") && strings.Contains(row[2], menuToggleAction)
		})
		require.True(t, found, name)
	}
	require.NotContains(t, strings.Join(Flatten(batches...), " "), "popup.")
}
