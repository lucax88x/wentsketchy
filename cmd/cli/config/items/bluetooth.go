package items

import (
	"context"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/textwidth"
)

const bluetoothItemName = "bluetooth"
const bluetoothDetailName = "bluetooth.detail"
const bluetoothMaxNameCharacters = 18

type BluetoothItem struct {
	logger      *slog.Logger
	command     command.Runner
	measureText func(string, string, string, float64) int
}

func NewBluetoothItem(logger *slog.Logger, runner command.Runner) BluetoothItem {
	return BluetoothItem{logger: logger, command: runner, measureText: textwidth.Measure}
}

func (item BluetoothItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	return initFramedCard(batches, position, bluetoothItemName, item)
}

func (item BluetoothItem) cardItems(position sketchybar.Position) (Batches, []string, error) {
	content, members, err := metricCardItems(position, metricCard{
		name: bluetoothItemName, primary: bluetoothItemName, secondary: bluetoothDetailName,
		icon: icons.Bluetooth, frequency: 10, callback: bluetoothItemName,
	})
	if err != nil {
		return nil, nil, err
	}
	menu, err := args.BuildCommand("bluetooth-menu")
	if err != nil {
		return nil, nil, err
	}
	return initIconCard(content, bluetoothItemName, bluetoothDetailName, menu), members, nil
}

func (item BluetoothItem) Update(
	ctx context.Context, batches Batches, _ sketchybar.Position, input *args.In,
) (Batches, error) {
	if input.Name != bluetoothItemName || !refreshEvent(input.Event) {
		return batches, nil
	}
	reading, err := item.read(ctx)
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	label, icon := "", icons.BluetoothOff
	if err != nil {
		item.logger.WarnContext(ctx, "bluetooth: reading unavailable", "operation", "devices", "error", err)
	} else {
		label, icon = reading.labels()
	}
	color := settings.Sketchybar.IconColor
	if label == "" {
		color = metricTint(color, "80")
	}
	label = cleanPopupText(label)
	return setIconCard(batches, input.Event, bluetoothItemName, label, icon, color,
		iconCardWidth(item.measureText, label, bluetoothMaxNameCharacters), bluetoothMaxNameCharacters), nil
}

var _ WentsketchyItem = BluetoothItem{}
