//nolint:testpackage // Exercise fixture parsers and independent sensor lines.
package items

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

const fansFixture = "Number of fans: 2.0\n0: Fan #0\nActual speed: 1500.3\n1: Fan #1\nActual speed: 1900.7\n"
const tempsFixture = "[INFO]: found 5 keys\n[TC10] 40\n[TC11] 60\n[TB0T] 70\n[TG0B] 0\n[TG0C] NaN\n"

func TestUnitFanReadings(t *testing.T) {
	for _, tc := range []struct{ output, label string }{
		{fansFixture, "1901 RPM"},
		{"Number of fans: 0.0\n", "No Fans"},
		{"Number of fans: 2\nActual speed: 0\nActual speed: 0", "Fans Off"},
		{"Actual speed: 1234", "1234 RPM"},
	} {
		label, err := parseFans(tc.output)
		require.NoError(t, err)
		require.Equal(t, tc.label, label)
	}
	for _, out := range []string{
		"", "unrecognized", "Number of fans: 2\nActual speed: 1234", "Number of fans: NaN",
		"Actual speed: -1", "Actual speed: NaN", "Actual speed: +Inf", "Actual speed: bad",
		"Number of fans: 0\nActual speed: 10", strings.Repeat("x", 70_000),
	} {
		label, err := parseFans(out)
		require.Error(t, err)
		require.Equal(t, unavailable, label)
	}
}

func TestUnitTemperatureReadings(t *testing.T) {
	got, err := parseTemperatures(tempsFixture)
	require.NoError(t, err)
	require.Equal(t, "70°/50°", got.label())
	got, err = parseTemperatures("[TB0T] 30\n[TC10] NaN\n[TC11] +Inf\n[TC12] -1\n[TC13] bad")
	require.NoError(t, err)
	require.Equal(t, "30°/N/A", got.label())
	for _, out := range []string{"", "[INFO]: found 247 keys", "[TC10] 0", "[TC10] +Inf", "broken 99", strings.Repeat("x", 70_000)} {
		_, err := parseTemperatures(out)
		require.Error(t, err)
	}
}

func TestUnitSensorsPartialFailuresAndRecovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	helper := filepath.Join(home, "Applications", "Stats.app", "Contents", "Resources", "smc")
	require.Equal(t, "/Applications/Stats.app/Contents/Resources/smc", statsHelperPath())
	require.NoError(t, os.MkdirAll(filepath.Dir(helper), 0700))
	require.NoError(t, os.WriteFile(helper, nil, 0700))
	for _, failed := range []string{"fans", "list"} {
		t.Run(failed, func(t *testing.T) {
			failing := true
			item := NewSensorsItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
				ctx context.Context, name string, argv ...string,
			) (string, error) {
				require.Equal(t, helper, name)
				_, ok := ctx.Deadline()
				require.True(t, ok)
				if failing && argv[0] == failed {
					return "", errors.New("helper unavailable")
				}
				if argv[0] == "fans" {
					return fansFixture, nil
				}
				require.Equal(t, []string{"list", "-t"}, argv)
				return tempsFixture, nil
			}))
			input := &args.In{Name: sensorsItemFansName, Event: "routine"}
			batches, err := item.Update(t.Context(), nil, "", input)
			require.NoError(t, err)
			if failed == "fans" {
				require.Contains(t, widgetSettings(t, batches, sensorsItemFansName), "label=N/A")
				require.Contains(t, widgetSettings(t, batches, sensorsItemTemperaturesName), "label=70°/50°")
			} else {
				require.Contains(t, widgetSettings(t, batches, sensorsItemFansName), "label=1901 RPM")
				require.Contains(t, widgetSettings(t, batches, sensorsItemTemperaturesName), "label=N/A")
			}
			failing = false
			input.Event = "display_change"
			batches, err = item.Update(t.Context(), nil, "", input)
			require.NoError(t, err)
			require.Equal(t, Batches{
				{"--set", sensorsItemFansName, "label=", "label=1901 RPM"},
				{"--set", sensorsItemTemperaturesName, "label=", "label=70°/50°"},
			}, batches)
		})
	}
}

func TestUnitFanWarningRetainsRejectedValue(t *testing.T) {
	for _, tc := range []struct {
		output, raw string
		index       int
	}{
		{"Number of fans: 2\n0: Fan #0\nActual speed: -1.0\n1: Fan #1\nActual speed: -1.0", "-1.0", 0},
		{"Number of fans: 2\n0: Fan #0\nActual speed: 1500\n1: Fan #1\nActual speed: NaN", "NaN", 1},
	} {
		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, nil))
		item := NewSensorsItem(logger, widgetRunnerFunc(func(_ context.Context, _ string, argv ...string) (string, error) {
			if argv[0] == "fans" {
				return tc.output, nil
			}
			return tempsFixture, nil
		}))
		batches, err := item.Update(t.Context(), nil, "", &args.In{Name: sensorsItemFansName, Event: "routine"})
		require.NoError(t, err)
		require.Contains(t, widgetSettings(t, batches, sensorsItemFansName), "label=N/A")
		var record struct {
			Error struct {
				Raw   string `json:"raw_value"`
				Index int    `json:"fan_index"`
				Unit  string `json:"unit"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal(logs.Bytes(), &record))
		require.Equal(t, tc.raw, record.Error.Raw)
		require.Equal(t, tc.index, record.Error.Index)
		require.Equal(t, "RPM", record.Error.Unit)
	}
}

func TestUnitSensorsNativeMenuFallsBackToApp(t *testing.T) {
	var calls [][]string
	item := NewSensorsItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		_ context.Context, name string, argv ...string,
	) (string, error) {
		calls = append(calls, append([]string{name}, argv...))
		if name == "/usr/bin/osascript" {
			return "", errors.New("not found")
		}
		return "", nil
	}))
	require.NoError(t, item.NativeMenu(t.Context()))
	require.Len(t, calls, 2)
	require.Contains(t, calls[0][2], `application process "TG Pro"`)
	require.Equal(t, []string{"/usr/bin/open", "-a", "TG Pro"}, calls[1])
}
