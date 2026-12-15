//nolint:testpackage // Exercise calendar arithmetic and fresh callback rendering with the shared popup fake.
package items

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/stretchr/testify/require"
)

type dateClock struct{ now time.Time }

func (clock *dateClock) Now() time.Time { return clock.now }

func TestUnitDateWeeks(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Zurich")
	require.NoError(t, err)
	for _, test := range []struct {
		year, month, days, weeks, firstColumn int
	}{
		{2021, 2, 28, 4, 0}, // A four-week month starting Monday.
		{2024, 2, 29, 5, 3}, // Leap year.
		{2100, 2, 28, 4, 0}, // Century that is not a leap year.
		{2000, 2, 29, 5, 1}, // Century that is a leap year.
		{2026, 3, 31, 6, 6}, // Sunday start, six weeks, and a DST transition.
	} {
		t.Run(fmt.Sprintf("%d-%02d", test.year, test.month), func(t *testing.T) {
			first := time.Date(test.year, time.Month(test.month), 1, 0, 0, 0, 0, zone)
			today := first.AddDate(0, 0, test.days-1)
			weeks := dateWeeks(first, today)
			require.Len(t, weeks, test.weeks)
			seen := 0
			for row, text := range weeks {
				require.Len(t, text, 35, "every week has seven equal-width cells")
				for column := range 7 {
					cell := strings.TrimSpace(text[column*5 : (column+1)*5])
					if cell == "" {
						continue
					}
					seen++
					number, err := strconv.Atoi(strings.TrimSpace(strings.Trim(cell, "[]")))
					require.NoError(t, err)
					require.Equal(t, seen, number)
					if number == 1 {
						require.Zero(t, row)
						require.Equal(t, test.firstColumn, column)
					}
					require.Equal(t, number == test.days, strings.Contains(cell, "["), "only today is marked")
				}
			}
			require.Equal(t, test.days, seen)
			require.NotContains(t, strings.Join(dateWeeks(first, first.AddDate(1, 0, 0)), ""), "[")
		})
	}
}

func TestUnitDateWidgetRollover(t *testing.T) {
	clock := &dateClock{now: time.Date(2026, time.December, 31, 23, 59, 0, 0, time.FixedZone("local", 3600))}
	item := NewDateItem(clock)
	batches, err := item.Init(t.Context(), "right", nil)
	require.NoError(t, err)
	properties := strings.Join(Flatten(batches...), "\n")
	require.Contains(t, properties, "label=Thu 31 Dec · 23:59")
	require.Contains(t, widgetSettings(t, batches, dateItemName),
		"label.font="+settings.Sketchybar.LabelFont+":"+settings.Sketchybar.LabelFontKind+":10.0")
	require.Contains(t, widgetSettings(t, batches, dateItemName),
		"icon.font="+settings.Sketchybar.IconFont+":"+settings.Sketchybar.IconFontKind+":12.0")
	require.Contains(t, Flatten(batches...), "update_freq=30")
	require.Contains(t, batches, []string{"--subscribe", dateItemName, events.SystemWoke, events.DisplayChange})
	require.Contains(t, properties, "'date-calendar' 'toggle'")
	require.NotContains(t, Flatten(batches...), "date.row.0", "calendar rows are created on first open")
	clock.now = clock.now.Add(time.Minute)
	for _, event := range []string{events.Routine, events.Forced, events.SystemWoke} {
		batches, err = item.Update(t.Context(), nil, "right", &args.In{Name: dateItemName, Event: event})
		require.NoError(t, err)
		require.Equal(t, Batches{{"--set", "date", "label=Fri 1 Jan · 00:00"}}, batches)
	}
	for _, display := range []string{"2", "1"} {
		clock.now = clock.now.Add(time.Second)
		batches, err = NewDateItem(clock).Update(t.Context(), nil, "right",
			&args.In{Name: dateItemName, Event: events.DisplayChange, Info: display})
		require.NoError(t, err)
		require.Equal(t, Batches{{"--set", "date", "label=", "label=Fri 1 Jan · 00:00"}}, batches)
	}
	for _, input := range []*args.In{{Name: "calendar", Event: events.Routine}, {Name: "date", Event: "mouse.exited.global"}} {
		batches, err = item.Update(t.Context(), nil, "right", input)
		require.NoError(t, err)
		require.Empty(t, batches)
	}
	clock.now = clock.now.Add(9*time.Hour + 7*time.Minute)
	batches, err = NewDateItem(clock).Update(t.Context(), nil, "right", &args.In{Name: dateItemName, Event: events.Routine})
	require.NoError(t, err)
	require.Equal(t, Batches{{"--set", "date", "label=Fri 1 Jan · 09:07"}}, batches)
}

func TestUnitDatePopupFreshCallbacks(t *testing.T) {
	clock := &dateClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.Local)}
	bar := &processPopupBar{props: map[string]map[string]string{"date": {}, "date.dismiss": {}}}
	callback := func(action string, month int) {
		t.Helper()
		require.NoError(t, NewDateItem(clock).Popup(t.Context(), bar, action, month))
	}
	callback("toggle", 0)
	require.Equal(t, "on", bar.props["date"]["popup.drawing"])
	require.Equal(t, "December 2026", bar.props["date.title"]["label"])
	require.Equal(t, "Wednesday, 9 December 2026", bar.props["date.header"]["label"])
	require.Contains(t, bar.props["date.row.2"]["label"], "[ 9]")
	require.Contains(t, bar.props["date.next"]["click_script"], "'page' '24313'")
	require.Contains(t, bar.props["date.refresh"]["click_script"], "'page' '0'")
	callback("page", 24313)
	require.Equal(t, "January 2027", bar.props["date.title"]["label"])
	callback("page", (2026-1)*12+3)
	require.Equal(t, "on", bar.props["date.row.6"]["drawing"])
	count := len(bar.props)
	callback("page", (2021-1)*12+2)
	require.Len(t, bar.props, count, "new callback processes reuse existing rows")
	for _, row := range []string{"date.row.5", "date.row.6"} {
		require.Equal(t, "on", bar.props[row]["drawing"], "every month keeps six week rows")
		require.Empty(t, bar.props[row]["label"])
	}
	callback("page", math.MinInt)
	require.Equal(t, "January 0001", bar.props["date.title"]["label"])
	require.Equal(t, "off", bar.props["date.previous"]["drawing"])
	callback("page", math.MaxInt)
	require.Equal(t, "December 9999", bar.props["date.title"]["label"])
	require.Equal(t, "off", bar.props["date.next"]["drawing"])
	clock.now = clock.now.AddDate(0, 1, 0)
	callback("page", 0)
	require.Equal(t, "January 2027", bar.props["date.title"]["label"])
	callback("toggle", 0)
	require.Equal(t, "off", bar.props["date"]["popup.drawing"])
	require.Equal(t, "off", bar.props["date.body"]["popup.drawing"])
	require.Empty(t, bar.props["date.dismiss"]["script"])
	callback("close", 0)
	delete(bar.props, "date")
	callback("toggle", 0)
	require.NotContains(t, bar.props, "date", "a stale callback must not recreate a removed host")
}

func TestUnitDatePopupGridLayout(t *testing.T) {
	// March starts on Sunday, so its first date follows six empty cells.
	clock := &dateClock{now: time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)}
	bar := &processPopupBar{props: map[string]map[string]string{"date": {}}}
	require.NoError(t, NewDateItem(clock).Popup(t.Context(), bar, "toggle", 0))
	for _, row := range []struct{ name, label, font string }{
		{"date.row.0", " Mon  Tue  Wed  Thu  Fri  Sat  Sun ", "Menlo:Bold:12.0"},
		{"date.row.1", strings.Repeat(" ", 30) + "[ 1] ", "Menlo:Bold:12.0"},
		{"date.row.2", "  2    3    4    5    6    7    8  ", "Menlo:Regular:12.0"},
	} {
		props := bar.props[row.name]
		require.Equal(t, row.label, props["label"], row.name)
		require.Equal(t, row.font, props["label.font"], row.name)
		require.Equal(t, "left", props["label.align"], row.name)
		require.Equal(t, "0", props["label.max_chars"], row.name)
	}
}
