package items

import (
	"context"
	"log/slog"
	"strconv"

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
const wifiCaption = "WI-FI"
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
	batches, err := initMetricCard(position, batches, metricCard{
		name: wifiItemName, primary: wifiItemName, secondary: wifiDetailName,
		icon: icons.WiFi, caption: wifiCaption,
		textWidth: item.labelWidth(unavailable, wifiCaption), frequency: 30, callback: wifiItemName,
	})
	if err != nil {
		return batches, err
	}
	menu, err := args.BuildCommand("wifi-menu")
	if err != nil {
		return batches, err
	}
	details, err := wifiDetailsAction("toggle", 0)
	if err != nil {
		return batches, err
	}
	click := `if [ "$BUTTON" = "right" ]; then ` + details + `; else ` + menu + `; fi`
	for _, name := range []string{wifiItemName, wifiDetailName} {
		batches = batch(batches, s("--set", name, "click_script="+click))
	}
	batches = batch(batches, s("--subscribe", wifiItemName, events.WifiChange))
	return wifiDetailsPopup().init(batches), nil
}

func (item WiFiItem) Update(
	ctx context.Context, batches Batches, _ sketchybar.Position, input *args.In,
) (Batches, error) {
	if input.Name != wifiItemName || (!periodicEvent(input.Event) && input.Event != events.WifiChange) {
		return batches, nil
	}
	reading, err := item.read(ctx)
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	label, detail, icon := unavailable, wifiCaption, icons.WiFiDisconnected
	color := metricTint(settings.Sketchybar.IconColor, "80")
	if err != nil {
		item.logger.WarnContext(ctx, "wifi: reading unavailable", "device", reading.device, "operation", "connection", "error", err)
	} else {
		label, detail = reading.labels()
	}
	if err == nil && reading.state == wifiConnected {
		icon, color = icons.WiFi, settings.Sketchybar.IconColor
	}
	label = cleanPopupText(label)
	width := strconv.Itoa(item.labelWidth(label, detail))
	batches = batch(batches, s("--set", wifiItemName, "label="+label, "label.width="+width,
		"label.max_chars="+strconv.Itoa(wifiMaxNameCharacters), "icon="+icon, "icon.color="+color))
	return batch(batches, s("--set", wifiDetailName, "label="+detail, "label.width="+width)), nil
}

func (item WiFiItem) labelWidth(label, detail string) int {
	visible := []rune(label)
	visible = visible[:min(len(visible), wifiMaxNameCharacters)]
	primary := item.measureText(string(visible), settings.Sketchybar.LabelFont, "Semibold", 11)
	secondary := item.measureText(detail, settings.Sketchybar.LabelFont, "Medium", 9)
	return max(primary, secondary) + 8 // Include the card's internal right padding.
}

func (reading wifiReading) labels() (string, string) {
	if reading.state != wifiConnected {
		return reading.state, wifiCaption
	}
	label := reading.ssid
	if label == "" {
		label = wifiTitle
	}
	return label, wifiConnected
}

var _ WentsketchyItem = WiFiItem{}
