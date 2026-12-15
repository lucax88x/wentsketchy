package items

import (
	"context"
	"slices"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const controlsItemName = "controls"

// cardWidget is a widget that can lend its items to a shared frame.
type cardWidget interface {
	WentsketchyItem
	// cardItems adds the widget's items without a frame and names the items a frame should span.
	cardItems(position sketchybar.Position) (Batches, []string, error)
}

// initFramedCard gives a widget its own frame.
func initFramedCard(batches Batches, position sketchybar.Position, name string, widget cardWidget) (Batches, error) {
	content, members, err := widget.cardItems(position)
	if err != nil {
		return batches, err
	}
	return framedCard(batches, position, name, content, members), nil
}

// ControlsItem draws Wi-Fi, Bluetooth and audio in one frame. Each keeps its own items,
// callbacks and menus, so it behaves exactly as the standalone widget does.
type ControlsItem struct {
	widgets []cardWidget
}

// ControlsMembers names the widgets controls contains, in visual order.
func ControlsMembers() []string {
	return []string{wifiItemName, bluetoothItemName, audioItemName}
}

func NewControlsItem(wifi WiFiItem, bluetooth BluetoothItem, audio AudioItem) ControlsItem {
	return ControlsItem{widgets: []cardWidget{wifi, bluetooth, audio}}
}

func (item ControlsItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	widgets := slices.Clone(item.widgets)
	if rightToLeft(position) {
		// Right-side items are laid out right to left; keep the visual order.
		slices.Reverse(widgets)
	}
	var content Batches
	var members []string
	for _, widget := range widgets {
		items, spans, err := widget.cardItems(position)
		if err != nil {
			return batches, err
		}
		content = append(content, items...)
		members = append(members, spans...)
	}
	return framedCard(batches, position, controlsItemName, content, members), nil
}

func (item ControlsItem) Update(
	ctx context.Context, batches Batches, position sketchybar.Position, input *args.In,
) (Batches, error) {
	var err error
	for _, widget := range item.widgets {
		if batches, err = widget.Update(ctx, batches, position, input); err != nil {
			return batches, err
		}
	}
	return batches, nil
}

var _ WentsketchyItem = ControlsItem{}
