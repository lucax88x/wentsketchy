package items

import (
	"context"
	"slices"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/clock"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
)

const dateItemName = "date"
const dateTimeFormat = "Mon 2 Jan · 15:04"

type DateItem struct {
	clock clock.Clock
}

func NewDateItem(clock clock.Clock) DateItem {
	return DateItem{clock: clock}
}

func (item DateItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	update, err := args.BuildEvent()
	if err != nil {
		return batches, err
	}
	click, err := dateAction("toggle", 0)
	if err != nil {
		return batches, err
	}
	options := sketchybar.ItemOptions{
		Display: displayActive,
		Padding: widgetPadding(),
		Icon: sketchybar.ItemIconOptions{
			Value: icons.Calendar,
			Font:  sketchybar.FontOptions{Font: settings.Sketchybar.IconFont, Kind: settings.Sketchybar.IconFontKind, Size: "12.0"},
			Padding: sketchybar.PaddingOptions{
				Left: settings.Sketchybar.IconPadding, Right: pointer(*settings.Sketchybar.IconPadding / 2),
			},
		},
		Label: sketchybar.ItemLabelOptions{
			Value:   item.clock.Now().Format(dateTimeFormat),
			Font:    sketchybar.FontOptions{Font: settings.Sketchybar.LabelFont, Kind: settings.Sketchybar.LabelFontKind, Size: "10.0"},
			Padding: sketchybar.PaddingOptions{Left: pointer(0), Right: settings.Sketchybar.IconPadding},
		},
		UpdateFreq: pointer(30), Updates: "on", Script: update, ClickScript: click,
	}
	if settings.Sketchybar.Style.IconBlocks {
		options.Icon.Padding.Right = settings.Sketchybar.IconPadding
	}
	options.Icon = iconBlock(options.Icon, dateItemName, *settings.Sketchybar.ItemHeight)
	batches = batch(batches, s("--add", "item", dateItemName, position))
	batches = batch(batches, m(s("--set", dateItemName), options.ToArgs()))
	batches = batch(batches, s("--subscribe", dateItemName, events.SystemWoke, events.DisplayChange))
	return datePopup().init(batches), nil
}

func (item DateItem) Update(_ context.Context, batches Batches, _ sketchybar.Position, input *args.In) (Batches, error) {
	if input.Name == dateItemName && refreshEvent(input.Event) {
		batches = setLabel(batches, input.Event, dateItemName, item.clock.Now().Format(dateTimeFormat))
	}
	return batches, nil
}

// Popup uses absolute month numbers in callbacks so navigation survives fresh processes and year changes.
func (item DateItem) Popup(ctx context.Context, bar sketchybar.API, action string, month int) error {
	view := datePopup()
	return withPopupLock(ctx, func() error {
		state, err := bar.QueryBar(ctx)
		if err != nil {
			return err
		}
		if !slices.Contains(state.Items, dateItemName) {
			return nil
		}
		closed, err := view.closeRequest(ctx, bar, action)
		if err != nil || closed {
			return err
		}
		now := item.clock.Now()
		if action != popupPageAction || month == 0 {
			month = dateMonthIndex(now)
		}
		batches, err := dateMonthBatches(now, month)
		if err != nil {
			return err
		}
		batches = append(view.contents(state.Items), view.layout(batches, state.Position)...)
		return view.present(ctx, bar, batches)
	})
}

var _ WentsketchyItem = DateItem{}
