//go:build darwin && nativeintegration

//nolint:testpackage // Inspect the batches produced by actual macOS helpers.
package items

import (
	"context"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestIntegrationCollectors(t *testing.T) {
	testutils.RequireNativeSession(t)
	logger := testutils.CreateTestLogger()
	runner := command.NewCommand(logger)
	for _, tc := range []struct {
		name  string
		item  WentsketchyItem
		label string
	}{
		{batteryItemName, NewBatteryItem(logger, runner), batteryItemName},
		{cpuItemPercentName, NewCPUItem(logger, runner), cpuItemPercentName},
		{sensorsItemFansName, NewSensorsItem(logger, runner), sensorsItemTemperaturesName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			start := time.Now()
			batches, err := tc.item.Update(ctx, nil, "", &args.In{Name: tc.name, Event: "routine"})
			require.NoError(t, err)
			require.NotContains(t, widgetSettings(t, batches, tc.label), "label=N/A")
			for _, row := range batches {
				require.NotContains(t, row, "label=NaN%")
			}
			t.Logf("collection took %s; batches: %v", time.Since(start), batches)
		})
	}
}
