package items

import (
	"context"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/textwidth"
)

const wifiItemName = "wifi"
const wifiDetailName = "wifi.detail"
const wifiMaxNameCharacters = 18

type WiFiItem struct {
	logger      *slog.Logger
	command     command.Runner
	measureText func(string, string, string, float64) int
}

func NewWiFiItem(logger *slog.Logger, runner command.Runner) WiFiItem {
	return WiFiItem{logger: logger, command: runner, measureText: textwidth.Measure}
}

func (item WiFiItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	return initFramedCard(batches, position, wifiItemName, item)
}

func (item WiFiItem) cardItems(position sketchybar.Position) (Batches, []string, error) {
	content, members, err := metricCardItems(position, metricCard{
		name: wifiItemName, primary: wifiItemName, secondary: wifiDetailName,
		icon: icons.WiFi, frequency: 30, callback: wifiItemName,
	})
	if err != nil {
		return nil, nil, err
	}
	menu, err := args.BuildCommand("wifi-menu")
	if err != nil {
		return nil, nil, err
	}
	details, err := wifiDetailsAction("toggle", 0)
	if err != nil {
		return nil, nil, err
	}
	click := `if [ "$BUTTON" = "right" ]; then ` + details + `; else ` + menu + `; fi`
	content = initIconCard(content, wifiItemName, wifiDetailName, click)
	content = batch(content, s("--subscribe", wifiItemName, events.WifiChange))
	return wifiDetailsPopup().init(content), members, nil
}

func (item WiFiItem) Update(
	ctx context.Context, batches Batches, _ sketchybar.Position, input *args.In,
) (Batches, error) {
	if input.Name != wifiItemName || (!refreshEvent(input.Event) && input.Event != events.WifiChange) {
		return batches, nil
	}
	reading, err := item.read(ctx)
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	label, icon := "", icons.WiFiDisconnected
	color := metricTint(settings.Sketchybar.IconColor, "80")
	if err != nil {
		item.logger.WarnContext(ctx, "wifi: reading unavailable", "device", reading.device, "operation", "connection", "error", err)
	} else if reading.state == wifiConnected {
		// A network name hidden by macOS leaves the connected icon on its own.
		label, icon, color = reading.ssid, icons.WiFi, settings.Sketchybar.IconColor
	}
	label = cleanPopupText(label)
	return setIconCard(batches, input.Event, wifiItemName, label, icon, color,
		iconCardWidth(item.measureText, label, wifiMaxNameCharacters), wifiMaxNameCharacters), nil
}

var _ WentsketchyItem = WiFiItem{}
