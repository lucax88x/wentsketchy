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

const metricCardHeight = 28
const fontStyleSemibold = "Semibold"

type metricCard struct {
	name, primary, secondary, icon string
	caption                        string
	textWidth, frequency           int
	callback                       string
	history                        bool
}

// All metric cards share the same frame and type hierarchy. Only their content width varies.
func initMetricCard(position sketchybar.Position, batches Batches, card metricCard) (Batches, error) {
	content, members, err := metricCardItems(position, card)
	if err != nil {
		return batches, err
	}
	return framedCard(batches, position, card.name, content, members), nil
}

// metricCardItems adds a card's items without a frame, returning the items its frame should span.
func metricCardItems(position sketchybar.Position, card metricCard) (Batches, []string, error) {
	script, err := args.BuildEvent()
	if err != nil {
		return nil, nil, fmt.Errorf("%s: build update event: %w", card.name, err)
	}
	primary := metricText(card, false)
	secondary := metricText(card, true)
	if card.callback == card.primary {
		primary.Script, primary.Updates, primary.UpdateFreq = script, "on", pointer(card.frequency)
	} else {
		secondary.Script, secondary.Updates, secondary.UpdateFreq = script, "on", pointer(card.frequency)
	}
	var content Batches
	rtl := rightToLeft(position)
	if rtl && card.history {
		content = metricHistory(content, position)
	}
	// Both text rows start at the same anchor; the transparent secondary icon preserves the text inset.
	content = batch(content, s("--add", "item", card.secondary, position))
	content = batch(content, m(s("--set", card.secondary), secondary.ToArgs()))
	content = batch(content, s("--add", "item", card.primary, position))
	content = batch(content, m(s("--set", card.primary), primary.ToArgs()))
	if !rtl && card.history {
		content = metricHistory(content, position)
	}
	content = batch(content, s("--subscribe", card.callback, events.SystemWoke, events.DisplayChange))
	members := []string{card.primary}
	if card.history {
		members = append(members, cpuItemSysName)
	}
	return content, members, nil
}

// framedCard draws one frame around content, with the widget gap on the frame's physical right.
// Zero-width overlays are deliberately left out of members: their text bounds would inflate the frame.
func framedCard(batches Batches, position sketchybar.Position, name string, content Batches, members []string) Batches {
	rtl := rightToLeft(position)
	if rtl {
		batches = initWidgetSpacer(batches, name+".spacer", position, "on")
	}
	batches = append(batches, content...)
	if !rtl {
		batches = initWidgetSpacer(batches, name+".spacer", position, "on")
	}
	batches = batch(batches, m(s("--add", "bracket", name+".bracket"), members))
	frame := sketchybar.BracketOptions{Background: metricFrame()}
	return batch(batches, m(s("--set", name+".bracket"), frame.ToArgs()))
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
			Padding: sketchybar.PaddingOptions{Left: pointer(8), Right: pointer(iconGap())},
		},
		Label: sketchybar.ItemLabelOptions{
			Value: unavailable, Width: pointer(card.textWidth), Align: "left", YOffset: pointer(5),
			Font:    sketchybar.FontOptions{Font: settings.Sketchybar.LabelFont, Kind: fontStyleSemibold, Size: "11.0"},
			Color:   sketchybar.ColorOptions{Color: settings.Sketchybar.LabelColor},
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(8)},
		},
	}
	if !secondary {
		text.Icon = iconBlock(text.Icon, card.name, metricCardHeight)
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
	return cardBracketFrame(sketchybar.BackgroundOptions{
		Drawing: "on", Height: pointer(metricCardHeight),
		Color:   sketchybar.ColorOptions{Color: metricSurface()},
		Border:  sketchybar.BorderOptions{Color: settings.Sketchybar.ItemBorderColor},
		Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
	})
}

func metricSurface() string {
	if settings.Sketchybar.SurfaceColor != "" {
		return settings.Sketchybar.SurfaceColor
	}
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
		{cpuItemUserName, settings.Sketchybar.Palette.Blue, 5, 0},
		{cpuItemSysName, settings.Sketchybar.Palette.Magenta, -5, 32},
	} {
		graph := sketchybar.GraphOptions{
			Display: displayActive, Width: pointer(track.width), YOffset: pointer(track.offset),
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: pointer(0)},
			Icon:    sketchybar.ItemIconOptions{Drawing: drawingOff}, Label: sketchybar.ItemLabelOptions{Drawing: drawingOff},
			Graph: sketchybar.ItemGraphOptions{Color: track.color, FillColor: metricTint(track.color, "20")},
			Background: sketchybar.BackgroundOptions{
				Drawing: "on", Height: pointer(8), CornerRadius: pointer(0), YOffset: pointer(0),
				Color:  sketchybar.ColorOptions{Color: colors.Transparent},
				Border: sketchybar.BorderOptions{Width: pointer(0)},
			},
		}
		batches = batch(batches, s("--add", "graph", track.name, position, "32"))
		batches = batch(batches, append(m(s("--set", track.name), graph.ToArgs()), "graph.line_width=1"))
	}
	return batches
}

// iconCardPadding balances the icon's left padding when the card shows no text.
const iconCardPadding = 8

// initIconCard turns a metric card into a single line: the icon alone until setIconCard gives it text.
func initIconCard(batches Batches, primary, secondary, click string) Batches {
	batches = batch(batches, s("--set", primary, "label.y_offset=0", "label.drawing=off",
		"icon.padding_right="+strconv.Itoa(iconCardPadding), "click_script="+click))
	return batch(batches, s("--set", secondary, "label.drawing=off", "icon.drawing=off", "click_script="+click))
}

// setIconCard shows the icon alone for an empty label, otherwise the icon beside one line of text.
func setIconCard(batches Batches, event, name, label, icon, color string, width, maxChars int) Batches {
	if label == "" {
		return setLabel(batches, event, name, "", "label.drawing=off",
			"icon.padding_right="+strconv.Itoa(iconCardPadding), "icon="+icon, "icon.color="+cardIconColor(color))
	}
	return setLabel(batches, event, name, label, "label.drawing=on", "label.width="+strconv.Itoa(width),
		"label.max_chars="+strconv.Itoa(maxChars), "icon.padding_right="+strconv.Itoa(iconGap()),
		"icon="+icon, "icon.color="+cardIconColor(color))
}

// iconCardWidth measures the visible part of a single-line label, including the card's right padding.
func iconCardWidth(measure func(string, string, string, float64) int, label string, maxChars int) int {
	visible := []rune(label)
	visible = visible[:min(len(visible), maxChars)]
	return measure(string(visible), settings.Sketchybar.LabelFont, "Semibold", 11) + 8
}
