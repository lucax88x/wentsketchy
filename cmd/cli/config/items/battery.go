package items

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
)

type BatteryItem struct {
	logger  *slog.Logger
	command command.Runner
}

func NewBatteryItem(logger *slog.Logger, runner command.Runner) BatteryItem {
	return BatteryItem{logger: logger, command: runner}
}

const batteryItemName = "battery"
const batteryDetailName = "battery.detail"

func (i BatteryItem) Init(
	_ context.Context,
	position sketchybar.Position,
	batches Batches,
) (Batches, error) {
	script, err := args.BuildEvent()
	if err != nil {
		return batches, fmt.Errorf("battery: build update event: %w", err)
	}
	percentage := batteryRow(false)
	percentage.Script, percentage.Updates, percentage.UpdateFreq = script, "on", pointer(120)
	if rightToLeft(position) {
		batches = initWidgetSpacer(batches, "battery.spacer", position, "on")
	}
	// The zero-width lower row and percentage share an anchor in both layout directions.
	batches = batch(batches, s("--add", "item", batteryDetailName, position))
	batches = batch(batches, m(s("--set", batteryDetailName), batteryRow(true).ToArgs()))
	batches = batch(batches, s("--add", "item", batteryItemName, position))
	batches = batch(batches, m(s("--set", batteryItemName), percentage.ToArgs()))
	if !rightToLeft(position) {
		batches = initWidgetSpacer(batches, "battery.spacer", position, "on")
	}
	// Only the percentage owns layout width; including the overlay would inflate the frame.
	batches = batch(batches, s("--add", "bracket", "battery.bracket", batteryItemName))
	batches = batch(batches, m(s("--set", "battery.bracket"), (sketchybar.BracketOptions{Background: metricFrame()}).ToArgs()))
	return batch(batches, s("--subscribe", batteryItemName, events.SystemWoke, events.PowerSourceChanged, events.DisplayChange)), nil
}

func batteryRow(glyph bool) sketchybar.ItemOptions {
	row := sketchybar.ItemOptions{
		Display: displayActive, Updates: drawingOff, ScrollTexts: drawingOff, YOffset: pointer(0),
		Padding:    sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
		Background: sketchybar.BackgroundOptions{Drawing: drawingOff},
		Icon:       sketchybar.ItemIconOptions{Drawing: drawingOff},
		Label: sketchybar.ItemLabelOptions{
			// Fixed label widths include padding: 28 points of content plus two 6-point insets.
			Drawing: "on", Value: unavailable, Width: pointer(40), Align: "center", YOffset: pointer(5),
			Font:    sketchybar.FontOptions{Font: settings.Sketchybar.LabelFont, Kind: fontStyleSemibold, Size: "10.0"},
			Color:   sketchybar.ColorOptions{Color: settings.Sketchybar.LabelColor},
			Padding: sketchybar.PaddingOptions{Left: pointer(6), Right: pointer(6)},
		},
	}
	if glyph {
		row.Width = pointer(0)
		row.Label.Value, row.Label.YOffset = icons.Battery100, pointer(-6)
		row.Label.Font = sketchybar.FontOptions{Font: settings.Sketchybar.IconFont, Kind: fontStyleRegular, Size: "13.0"}
		row.Label.Color.Color = settings.Sketchybar.IconColor
	}
	return row
}

func (i BatteryItem) Update(
	ctx context.Context,
	batches Batches,
	_ sketchybar.Position,
	input *args.In,
) (Batches, error) {
	if input.Name != batteryItemName || (!refreshEvent(input.Event) && input.Event != events.PowerSourceChanged) {
		return batches, nil
	}
	collectCtx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	out, err := i.command.Run(collectCtx, "pmset", "-g", "batt")
	percentage := 0
	if err == nil {
		percentage, err = parseBatteryPercentage(out)
	}
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	icon, color := icons.Battery100, settings.Sketchybar.IconColor
	label := unavailable
	if err != nil {
		i.logger.WarnContext(ctx, "battery: reading unavailable", "program", "pmset", "operation", "battery", "error", err)
	} else {
		icon, color = getBatteryStatus(float64(percentage))
		label = fmt.Sprintf("%d%%", percentage)
	}
	batches = setLabel(batches, input.Event, batteryItemName, label)
	return setLabel(batches, input.Event, batteryDetailName, icon, "label.color="+color), nil
}

// pmset exposes the user-visible charge without relying on undocumented raw capacity keys.
func parseBatteryPercentage(out string) (int, error) {
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "-InternalBattery-") {
			continue
		}
		fields := strings.Fields(line)
		for _, field := range fields {
			value, ok := strings.CutSuffix(field, "%;")
			if !ok {
				continue
			}
			percentage, err := strconv.Atoi(value)
			if err != nil || percentage < 0 || percentage > 100 {
				return 0, fmt.Errorf("battery: invalid percentage: value=%q; expected an integer from 0 to 100", logging.Excerpt(value))
			}
			return percentage, nil
		}
	}
	return 0, fmt.Errorf("battery: no valid internal battery reading: output=%q", logging.Excerpt(out))
}

func getBatteryStatus(percentage float64) (string, string) {
	switch {
	case percentage >= 80 && percentage <= 100:
		return icons.Battery100, settings.Sketchybar.Palette.Battery[0]
	case percentage >= 70 && percentage < 80:
		return icons.Battery75, settings.Sketchybar.Palette.Battery[1]
	case percentage >= 40 && percentage < 70:
		return icons.Battery50, settings.Sketchybar.Palette.Battery[2]
	case percentage >= 10 && percentage < 40:
		return icons.Battery25, settings.Sketchybar.Palette.Battery[3]
	case percentage >= 0 && percentage < 10:
		return icons.Battery0, settings.Sketchybar.Palette.Battery[4]
	default:
		return "", "" // Handle invalid percentages
	}
}

var _ WentsketchyItem = (*BatteryItem)(nil)
