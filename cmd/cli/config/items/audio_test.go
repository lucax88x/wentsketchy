//nolint:testpackage // Exercise volume parsing and fresh callback rendering.
package items

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitAudioParsing(t *testing.T) {
	volume := func(v int) *int { return &v }
	for output, want := range map[string]audioReading{
		"45,false\n":                  {volume: volume(45)},
		"0,false":                     {volume: volume(0)},
		"100,true":                    {volume: volume(100), muted: true},
		"missing value,false":         {},
		"missing value,missing value": {},
	} {
		reading, err := parseAudio(output)
		require.NoError(t, err, output)
		require.Equal(t, want, reading, output)
	}
	for _, output := range []string{"", "45", "abc,false", "101,false", "-1,false", "45,maybe"} {
		_, err := parseAudio(output)
		require.Error(t, err, output)
	}
}

func audioFixtureItem(t *testing.T, output *string) AudioItem {
	t.Helper()
	item := NewAudioItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), collectionTimeout)
		require.Equal(t, "/usr/bin/osascript", name)
		require.Equal(t, []string{"-e", audioVolumeScript}, argv)
		if *output == "error" {
			return "", errors.New("collector failed")
		}
		return *output, nil
	}))
	item.measureText = func(text, _, _ string, _ float64) int { return len([]rune(text)) * 5 }
	return item
}

func TestUnitAudioEventsAndRecovery(t *testing.T) {
	output := ""
	item := audioFixtureItem(t, &output)
	for _, test := range []struct{ output, label, icon string }{
		{"80,false", "80%", icons.VolumeHigh},
		{"50,false", "50%", icons.VolumeMedium},
		{"10,false", "10%", icons.VolumeLow},
		{"0,false", "0%", icons.VolumeMuted},
		{"50,true", "", icons.VolumeMuted},
		{"missing value,false", "", icons.VolumeHigh},
		{"error", "", icons.VolumeOff},
		{"80,false", "80%", icons.VolumeHigh},
	} {
		output = test.output
		for _, event := range []string{
			events.Routine, events.Forced, events.SystemWoke, events.DisplayChange, events.VolumeChange,
		} {
			batches, err := item.Update(t.Context(), nil, "right", &args.In{Name: audioItemName, Event: event})
			require.NoError(t, err)
			settings := widgetSettings(t, batches, audioItemName)
			require.Contains(t, settings, "label="+test.label)
			require.Contains(t, settings, "icon="+test.icon)
			if test.label == "" {
				require.Contains(t, settings, "label.drawing=off", "the icon alone must carry idle states")
			} else {
				require.Contains(t, settings, "label.drawing=on")
				require.Contains(t, settings, "label.width="+strconv.Itoa(len([]rune(test.label))*5+8))
			}
		}
	}
	for _, input := range []*args.In{
		{Name: audioDetailName, Event: events.Routine}, {Name: audioItemName, Event: events.MouseClicked},
	} {
		batches, err := item.Update(t.Context(), nil, "right", input)
		require.NoError(t, err)
		require.Empty(t, batches)
	}
}

func TestUnitAudioInitSubscribesAndOpensNativeMenu(t *testing.T) {
	output := "50,false"
	batches, err := audioFixtureItem(t, &output).Init(t.Context(), "right", nil)
	require.NoError(t, err)
	for _, name := range []string{audioItemName, audioDetailName} {
		var settings []string
		for _, row := range batches {
			if row[0] == "--set" && row[1] == name {
				settings = row[2:]
			}
		}
		require.Contains(t, settings, "label.drawing=off", "the card starts icon-only")
		require.Contains(t, strings.Join(settings, " "), "audio-menu")
	}
	require.Contains(t, batches, []string{"--subscribe", audioItemName, events.VolumeChange})
}

func TestUnitAudioNativeMenuCancellation(t *testing.T) {
	item := NewAudioItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, name string, argv ...string,
	) (string, error) {
		require.Equal(t, "/usr/bin/osascript", name)
		require.Contains(t, argv[1], `"com.apple.menuextra.sound"`)
		<-ctx.Done()
		return "", ctx.Err()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, item.NativeMenu(ctx), context.DeadlineExceeded)
}
