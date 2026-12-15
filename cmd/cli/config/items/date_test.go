//nolint:testpackage // Exercise calendar arithmetic and fresh callback rendering with the shared popup fake.
package items

import (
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
