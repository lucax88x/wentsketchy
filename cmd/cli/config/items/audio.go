package items

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/textwidth"
)

const audioItemName = "audio"
const audioDetailName = "audio.detail"
const audioMaxLabelCharacters = 4

// AudioItem shows the output volume and opens the native Sound menu on click.
type AudioItem struct {
	logger      *slog.Logger
	command     command.Runner
	measureText func(string, string, string, float64) int
}

func NewAudioItem(logger *slog.Logger, runner command.Runner) AudioItem {
	return AudioItem{logger: logger, command: runner, measureText: textwidth.Measure}
}

func (item AudioItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	return initFramedCard(batches, position, audioItemName, item)
}

func (item AudioItem) cardItems(position sketchybar.Position) (Batches, []string, error) {
	content, members, err := metricCardItems(position, metricCard{
		name: audioItemName, primary: audioItemName, secondary: audioDetailName,
		icon: icons.VolumeHigh, frequency: 30, callback: audioItemName,
	})
	if err != nil {
		return nil, nil, err
	}
	menu, err := args.BuildCommand("audio-menu")
	if err != nil {
		return nil, nil, err
	}
	content = initIconCard(content, audioItemName, audioDetailName, menu)
	return batch(content, s("--subscribe", audioItemName, events.VolumeChange)), members, nil
}

func (item AudioItem) Update(
	ctx context.Context, batches Batches, _ sketchybar.Position, input *args.In,
) (Batches, error) {
	if input.Name != audioItemName || (!refreshEvent(input.Event) && input.Event != events.VolumeChange) {
		return batches, nil
	}
	reading, err := item.read(ctx)
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	label, icon := "", icons.VolumeOff
	if err != nil {
		item.logger.WarnContext(ctx, "audio: reading unavailable", "program", "osascript", "operation", "volume", "error", err)
	} else {
		label, icon = reading.labels()
	}
	color := settings.Sketchybar.IconColor
	if label == "" {
		color = metricTint(color, "80")
	}
	return setIconCard(batches, input.Event, audioItemName, label, icon, color,
		iconCardWidth(item.measureText, label, audioMaxLabelCharacters), audioMaxLabelCharacters), nil
}

type audioReading struct {
	// volume is nil when the output device has no software volume, such as HDMI or some USB interfaces.
	volume *int
	muted  bool
}

// AppleScript's volume settings need no extra tools or permissions.
const audioVolumeScript = `set s to get volume settings
return (output volume of s as text) & "," & (output muted of s as text)`

func (item AudioItem) read(ctx context.Context) (audioReading, error) {
	ctx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	output, err := item.command.Run(ctx, "/usr/bin/osascript", "-e", audioVolumeScript)
	if err != nil {
		return audioReading{}, fmt.Errorf("audio: read volume: %w", err)
	}
	return parseAudio(output)
}

func parseAudio(output string) (audioReading, error) {
	volumeText, mutedText, ok := strings.Cut(strings.TrimSpace(output), ",")
	if !ok {
		return audioReading{}, fmt.Errorf("audio: unexpected volume settings: output=%q", logging.Excerpt(output))
	}
	var reading audioReading
	switch mutedText {
	case "true":
		reading.muted = true
	case "false", "missing value":
	default:
		return audioReading{}, fmt.Errorf("audio: invalid mute state: value=%q", logging.Excerpt(mutedText))
	}
	if volumeText == "missing value" {
		return reading, nil
	}
	volume, err := strconv.Atoi(volumeText)
	if err != nil || volume < 0 || volume > 100 {
		return audioReading{}, fmt.Errorf("audio: invalid volume: value=%q; expected an integer from 0 to 100",
			logging.Excerpt(volumeText))
	}
	reading.volume = &volume
	return reading, nil
}

// labels returns the volume percentage, empty when the icon alone says enough.
func (reading audioReading) labels() (string, string) {
	switch {
	case reading.muted:
		return "", icons.VolumeMuted
	case reading.volume == nil:
		return "", icons.VolumeHigh
	}
	volume := *reading.volume
	label := strconv.Itoa(volume) + "%"
	switch {
	case volume == 0:
		return label, icons.VolumeMuted
	case volume < 34:
		return label, icons.VolumeLow
	case volume < 67:
		return label, icons.VolumeMedium
	default:
		return label, icons.VolumeHigh
	}
}

// NativeMenu opens Apple's Sound menu; macOS handles the volume slider and output devices.
func (item AudioItem) NativeMenu(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return openMenuExtra(ctx, item.command, "com.apple.menuextra.sound", "audio", "Sound")
}

var _ WentsketchyItem = AudioItem{}
