package items

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const statsHelper = "Applications/Stats.app/Contents/Resources/smc"

func statsHelperPath() string {
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		if path, err := exec.LookPath(filepath.Join(home, statsHelper)); err == nil {
			return path
		}
	}
	return "/" + statsHelper
}

type SensorsItem struct {
	logger  *slog.Logger
	command command.Runner
}

func NewSensorsItem(logger *slog.Logger, command command.Runner) SensorsItem {
	return SensorsItem{
		logger,
		command,
	}
}

const sensorsBracketName = "sensors.bracket"
const sensorsItemFansName = "sensors.fans"
const sensorsItemTemperaturesName = "sensors.temperatures"
const sensorsItemSpacerName = "sensors.spacer"

func (i SensorsItem) Init(
	_ context.Context,
	position sketchybar.Position,
	batches Batches,
) (Batches, error) {
	batches, err := initMetricCard(position, batches, metricCard{
		name:    "sensors",
		primary: sensorsItemTemperaturesName, secondary: sensorsItemFansName, icon: icons.ThermoMedium, caption: "FANS",
		textWidth: 56, frequency: 4, callback: sensorsItemFansName,
	})
	if err != nil {
		return batches, err
	}
	menu, err := args.BuildCommand(SensorsMenuCommand)
	if err != nil {
		return batches, fmt.Errorf("sensors: build menu command: %w", err)
	}
	for _, name := range []string{sensorsItemTemperaturesName, sensorsItemFansName} {
		batches = batch(batches, s("--set", name, "click_script="+menu))
	}
	return batches, nil
}

// SensorsMenuCommand opens the TG Pro popup.
const SensorsMenuCommand = "sensors-menu"

const tgProApp = "TG Pro"

// NativeMenu presses TG Pro's menu bar icon, like the VPN clients' icons.
// When macOS hides it from Accessibility, it opens TG Pro instead.
func (i SensorsItem) NativeMenu(ctx context.Context) error {
	_, pressErr := i.command.Run(ctx, "/usr/bin/osascript", "-e", vpnMenuScript(tgProApp))
	if pressErr == nil {
		return nil
	}
	i.logger.DebugContext(ctx, "sensors: TG Pro menu item unavailable, opening app", "error", pressErr)
	if _, err := i.command.Run(ctx, "/usr/bin/open", "-a", tgProApp); err != nil {
		return fmt.Errorf("sensors: open %s: %w", tgProApp, errors.Join(pressErr, err))
	}
	return nil
}

func (i SensorsItem) Update(
	ctx context.Context,
	batches Batches,
	_ sketchybar.Position,
	input *args.In,
) (Batches, error) {
	if input.Name != sensorsItemFansName || !refreshEvent(input.Event) {
		return batches, nil
	}
	collectCtx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	helper := statsHelperPath()
	fans, fanErr := i.command.Run(collectCtx, helper, "fans")
	fanLabel := unavailable
	if fanErr == nil {
		fanLabel, fanErr = parseFans(fans)
	}
	temps, tempErr := i.command.Run(collectCtx, helper, "list", "-t")
	temperatureLabel := unavailable
	if tempErr == nil {
		var reading temperatures
		reading, tempErr = parseTemperatures(temps)
		if tempErr == nil {
			temperatureLabel = reading.label()
		}
	}
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	if fanErr != nil {
		i.logger.WarnContext(ctx, "sensors: fan reading unavailable", "program", helper, "operation", "fans", "error", fanErr)
	}
	if tempErr != nil {
		i.logger.WarnContext(ctx, "sensors: temperature reading unavailable", "program", helper, "operation", "list", "error", tempErr)
	}
	batches = setLabel(batches, input.Event, sensorsItemFansName, fanLabel)
	return setLabel(batches, input.Event, sensorsItemTemperaturesName, temperatureLabel), nil
}

type fanReadingError struct {
	index int
	raw   string
}

func (err *fanReadingError) Error() string {
	return fmt.Sprintf("sensors: invalid fan speed: fan=%d value=%q RPM; expected a finite nonnegative speed", err.index, err.raw)
}

func (err *fanReadingError) LogValue() slog.Value {
	return slog.GroupValue(slog.String("message", err.Error()), slog.Int("fan_index", err.index),
		slog.String("raw_value", err.raw), slog.String("unit", "RPM"), slog.String("expected", "finite nonnegative speed"))
}

func parseFans(out string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(out))
	count := -1.0
	speeds := 0
	maximum := 0.0
	fanIndex := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		fanIndex = parseFanIndex(line, fanIndex)
		if value, ok := strings.CutPrefix(line, "Number of fans:"); ok {
			number, err := parseFanCount(value)
			if err != nil {
				return unavailable, err
			}
			count = number
		}
		if value, ok := strings.CutPrefix(line, "Actual speed:"); ok {
			speed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || !finite(speed) || speed < 0 {
				return unavailable, &fanReadingError{index: fanIndex, raw: logging.Excerpt(strings.TrimSpace(value))}
			}
			speeds++
			fanIndex++
			maximum = max(maximum, speed)
		}
	}
	if err := scanner.Err(); err != nil {
		return unavailable, fmt.Errorf("sensors: read fans: %w", err)
	}
	if count == 0 && speeds == 0 {
		return "No Fans", nil
	}
	if speeds == 0 || (count >= 0 && count != float64(speeds)) {
		return unavailable, fmt.Errorf("sensors: incomplete fan readings: reported_fans=%g actual_readings=%d", count, speeds)
	}
	if maximum == 0 {
		return "Fans Off", nil
	}
	return fmt.Sprintf("%.0f RPM", maximum), nil
}

func parseFanIndex(line string, fallback int) int {
	index, _, ok := strings.Cut(line, ": Fan #")
	if !ok {
		return fallback
	}
	parsed, err := strconv.Atoi(index)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseFanCount(value string) (float64, error) {
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || !finite(number) || number < 0 || number != math.Trunc(number) {
		return 0, fmt.Errorf("sensors: invalid fan count: value=%q; expected a finite nonnegative integer", logging.Excerpt(value))
	}
	return number, nil
}

type temperatures struct {
	highest     float64
	averageCPUs float64
}

func (t temperatures) label() string {
	highest, average := unavailable, unavailable
	if t.highest > 0 {
		highest = fmt.Sprintf("%.0f°", t.highest)
	}
	if t.averageCPUs > 0 {
		average = fmt.Sprintf("%.0f°", t.averageCPUs)
	}
	return highest + "/" + average
}

func parseTemperatures(out string) (temperatures, error) {
	var result temperatures
	var count int
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) != 2 || len(fields[0]) != 6 || !strings.HasPrefix(fields[0], "[T") || !strings.HasSuffix(fields[0], "]") {
			continue
		}
		temp, err := strconv.ParseFloat(fields[1], 64)
		if err != nil || !finite(temp) || temp <= 0 {
			continue
		}
		result.highest = max(result.highest, temp)
		if strings.HasPrefix(fields[0], "[TC") {
			count++
			result.averageCPUs += (temp - result.averageCPUs) / float64(count)
		}
	}
	if err := scanner.Err(); err != nil {
		return temperatures{}, fmt.Errorf("sensors: read temperatures: %w", err)
	}
	if result.highest == 0 {
		return temperatures{}, fmt.Errorf("sensors: no valid temperatures: output=%q", logging.Excerpt(out))
	}
	return result, nil
}

var _ WentsketchyItem = (*SensorsItem)(nil)
