package items

import (
	"fmt"
	"strconv"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
)

const fontStyleRegular = "Regular"

type metricCard struct {
	name, primary, secondary, icon string
	caption                        string
	textWidth, frequency           int
	callback                       string
	history                        bool
}

// All metric cards share the same frame and type hierarchy. Only their content width varies.
func initMetricCard(position sketchybar.Position, batches Batches, card metricCard) (Batches, error) {
	script, err := args.BuildEvent()
	if err != nil {
		return batches, fmt.Errorf("%s: build update event: %w", card.name, err)
	}
	primary := metricText(card, false)
	secondary := metricText(card, true)
	if card.callback == card.primary {
		primary.Script, primary.Updates, primary.UpdateFreq = script, "on", pointer(card.frequency)
	} else {
		secondary.Script, secondary.Updates, secondary.UpdateFreq = script, "on", pointer(card.frequency)
	}
	var content Batches
	content = batch(content, s("--add", "item", card.secondary, position))
	content = batch(content, m(s("--set", card.secondary), secondary.ToArgs()))
	content = batch(content, s("--add", "item", card.primary, position))
	content = batch(content, m(s("--set", card.primary), primary.ToArgs()))
	rtl := rightToLeft(position)
	if rtl {
		batches = initWidgetSpacer(batches, card.name+".spacer", position, "on")
		if card.history {
			batches = metricHistory(batches, position)
		}
	}
	// Both text rows start at the same anchor; the transparent secondary icon preserves the text inset.
	batches = append(batches, content...)
	if !rtl {
		if card.history {
			batches = metricHistory(batches, position)
		}
		batches = initWidgetSpacer(batches, card.name+".spacer", position, "on")
	}
	members := []string{card.primary}
	if card.history {
		members = append(members, cpuItemSysName)
	}
	// Zero-width overlays are deliberately excluded: their text bounds would inflate the frame.
	batches = batch(batches, m(s("--add", "bracket", card.name+".bracket"), members))
	frame := sketchybar.BracketOptions{Background: metricFrame()}
	batches = batch(batches, m(s("--set", card.name+".bracket"), frame.ToArgs()))
	return batch(batches, s("--subscribe", card.callback, events.SystemWoke)), nil
}

func metricText(card metricCard, secondary bool) sketchybar.ItemOptions {
	text := sketchybar.ItemOptions{
		Display: displayActive, ScrollTexts: drawingOff, YOffset: pointer(0),
		Padding:    sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
		Background: sketchybar.BackgroundOptions{Drawing: drawingOff},
		Icon: sketchybar.ItemIconOptions{
			Drawing: "on", Value: card.icon,
			Font:    sketchybar.FontOptions{Font: settings.Sketchybar.IconFont, Kind: fontStyleRegular, Size: "14.0"},
			Color:   sketchybar.ColorOptions{Color: settings.Sketchybar.IconColor},
			Padding: sketchybar.PaddingOptions{Left: pointer(8), Right: pointer(4)},
		},
		Label: sketchybar.ItemLabelOptions{
			Value: unavailable, Width: pointer(card.textWidth), Align: "left", YOffset: pointer(5),
			Font:    sketchybar.FontOptions{Font: settings.Sketchybar.LabelFont, Kind: "Semibold", Size: "11.0"},
			Color:   sketchybar.ColorOptions{Color: settings.Sketchybar.LabelColor},
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(8)},
		},
	}
	if secondary {
		text.Width = pointer(0)
		text.Icon.Color.Color = colors.Transparent
		text.Label.Value = card.caption
		text.Label.YOffset = pointer(-6)
		text.Label.Font.Kind, text.Label.Font.Size = "Medium", "9.0"
		text.Label.Color.Color = metricTint(settings.Sketchybar.LabelColor, "cc")
	}
	return text
}

func metricFrame() sketchybar.BackgroundOptions {
	return withFrameGeometry(sketchybar.BackgroundOptions{
		Drawing: "on", Height: pointer(28),
		Color:   sketchybar.ColorOptions{Color: metricSurface()},
		Border:  sketchybar.BorderOptions{Color: settings.Sketchybar.ItemBorderColor},
		Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
	})
}

func metricSurface() string {
	foreground := settings.Sketchybar.LabelColor
	if len(foreground) != 10 {
		return settings.Sketchybar.ItemBackgroundColor
	}
	rgb, err := strconv.ParseUint(foreground[4:], 16, 32)
	if err != nil {
		return settings.Sketchybar.ItemBackgroundColor
	}
	brightness := 299*(rgb>>16) + 587*((rgb>>8)&255) + 114*(rgb&255)
	if brightness > 128000 {
		return metricTint(colors.Black1, "e6")
	}
	return metricTint(colors.White, "40")
}

func metricTint(color, alpha string) string {
	if len(color) != 10 {
		return color
	}
	return "0x" + alpha + color[4:]
}

func metricHistory(batches Batches, position sketchybar.Position) Batches {
	for _, track := range []struct {
		name, color   string
		offset, width int
	}{
		{cpuItemUserName, colors.Blue, 5, 0},
		{cpuItemSysName, colors.Magenta, -5, 32},
	} {
		graph := sketchybar.GraphOptions{
			Display: displayActive, Width: pointer(track.width), YOffset: pointer(track.offset),
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
			Icon:    sketchybar.ItemIconOptions{Drawing: drawingOff}, Label: sketchybar.ItemLabelOptions{Drawing: drawingOff},
			Graph: sketchybar.ItemGraphOptions{Color: track.color, FillColor: metricTint(track.color, "20")},
			Background: sketchybar.BackgroundOptions{
				Drawing: "on", Height: pointer(8), CornerRadius: pointer(0),
				Color:  sketchybar.ColorOptions{Color: colors.Transparent},
				Border: sketchybar.BorderOptions{Width: pointer(0)},
			},
		}
		batches = batch(batches, s("--add", "graph", track.name, position, "32"))
		batches = batch(batches, append(m(s("--set", track.name), graph.ToArgs()), "graph.line_width=1"))
	}
	return batches
}
