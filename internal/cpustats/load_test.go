//nolint:testpackage // Verify counter math independent of the host CPU.
package cpustats

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnitLoadBetween(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after ticks
		want          Load
	}{
		{"normal", ticks{100, 200, 300, 400}, ticks{120, 220, 350, 410}, Load{User: 30, System: 20, Idle: 50}},
		{"wraparound", ticks{math.MaxUint32 - 4, 0, 0, 0}, ticks{5, 10, 20, 0}, Load{User: 25, System: 25, Idle: 50}},
		{"idle", ticks{}, ticks{0, 0, 100, 0}, Load{Idle: 100}},
		{"wide total", ticks{}, ticks{math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxUint32}, Load{User: 50, System: 25, Idle: 25}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := loadBetween(tc.before, tc.after)
			require.NoError(t, err)
			require.True(t, got.Valid())
			require.InDelta(t, tc.want.User, got.User, .0001)
			require.InDelta(t, tc.want.System, got.System, .0001)
			require.InDelta(t, tc.want.Idle, got.Idle, .0001)
		})
	}
	_, err := loadBetween(ticks{1, 2, 3, 4}, ticks{1, 2, 3, 4})
	require.ErrorContains(t, err, "before=[1 2 3 4] after=[1 2 3 4]")
	for _, load := range []Load{{User: math.NaN()}, {Idle: math.Inf(1)}, {User: -1, Idle: 101}, {User: 100, System: 100}, {}} {
		require.False(t, load.Valid())
	}
}

func TestUnitParseTopFallback(t *testing.T) {
	got, err := parseTop("Processes: 10 total\nCPU usage: 23% user, 17.5% sys, 59.5% idle\n")
	require.NoError(t, err)
	require.Equal(t, Load{User: 23, System: 17.5, Idle: 59.5}, got)
	for _, out := range []string{"", "CPU usage: bad", "CPU usage: NaN% user, 0% sys, 100% idle", "CPU usage: 90% user, 90% sys, 0% idle"} {
		_, err := parseTop(out)
		require.Error(t, err)
	}
}
