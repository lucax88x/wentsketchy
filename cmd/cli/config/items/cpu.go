package items

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/cpustats"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

type CPUItem struct {
	logger   *slog.Logger
	command  command.Runner
	readLoad func(context.Context, command.Runner) (cpustats.Load, error)
}

func NewCPUItem(logger *slog.Logger, runner command.Runner) CPUItem {
	return CPUItem{logger: logger, command: runner, readLoad: cpustats.Read}
}

const cpuBracketName = "cpu.bracket"
const cpuItemTopName = "cpu.top"
const cpuItemPercentName = "cpu.percent"
const cpuItemSysName = "cpu.sys"
const cpuItemUserName = "cpu.user"
const cpuItemSpacerName = "cpu.spacer"

func (i CPUItem) Init(
	_ context.Context,
	position sketchybar.Position,
	batches Batches,
) (Batches, error) {
	batches, err := initMetricCard(position, batches, metricCard{
		name:    "cpu",
		primary: cpuItemPercentName, secondary: cpuItemTopName, icon: icons.CPU, caption: "TOP PROCESS",
		textWidth: 72, frequency: 4, callback: cpuItemPercentName, history: true,
	})
	if err != nil {
		return batches, err
	}
	script, err := args.BuildCommand("cpu-processes", menuToggleAction)
	if err != nil {
		return batches, err
	}
	for _, name := range []string{cpuItemPercentName, cpuItemTopName, cpuItemUserName, cpuItemSysName} {
		batches = batch(batches, s("--set", name, "click_script="+script))
	}
	return batches, nil
}

func (i CPUItem) Update(
	ctx context.Context,
	batches Batches,
	_ sketchybar.Position,
	input *args.In,
) (Batches, error) {
	if input.Name != cpuItemPercentName || !refreshEvent(input.Event) {
		return batches, nil
	}
	collectCtx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	// The process query runs during the native counter sampling window.
	type loadResult struct {
		load cpustats.Load
		err  error
	}
	result := make(chan loadResult, 1)
	go func() {
		defer logging.Panic(collectCtx, i.logger.With("worker", "sampler"))
		load, err := i.readLoad(collectCtx, i.command)
		result <- loadResult{load, err}
	}()
	top, processErr := i.getTopProcess(collectCtx)
	sampled := <-result
	if ctx.Err() != nil {
		return batches, ctx.Err()
	}
	topLabel, loadLabel := unavailable, unavailable
	if processErr != nil {
		i.logger.WarnContext(ctx, "cpu: process reading unavailable", "program", "ps", "operation", "top_process", "error", processErr)
	} else {
		topLabel = fmt.Sprintf("%s · %.0f%%", truncateString(top.name, 8), top.cpu)
	}
	if sampled.err == nil && !sampled.load.Valid() {
		sampled.err = fmt.Errorf("cpu: invalid aggregate sample: user=%g system=%g idle=%g; expected percentages totaling 100",
			sampled.load.User, sampled.load.System, sampled.load.Idle)
	}
	if sampled.err != nil {
		i.logger.WarnContext(ctx, "cpu: aggregate reading unavailable", "operation", "aggregate_sample", "error", sampled.err)
	} else {
		loadLabel = fmt.Sprintf("%.0f%%", math.Min(100, sampled.load.System+sampled.load.User))
		batches = batch(batches, s("--push", cpuItemSysName, fmt.Sprintf("%.2f", sampled.load.System/100)))
		batches = batch(batches, s("--push", cpuItemUserName, fmt.Sprintf("%.2f", sampled.load.User/100)))
	}
	batches = setLabel(batches, input.Event, cpuItemPercentName, loadLabel)
	return setLabel(batches, input.Event, cpuItemTopName, topLabel), nil
}

type process struct {
	pid    int
	cpu    float64
	memory float64
	name   string
}

func (i CPUItem) getTopProcess(ctx context.Context) (*process, error) {
	out, err := i.command.Run(ctx, "ps", "-A", "-r", "-c", "-o", "pid=,%cpu=,comm=")
	if err != nil {
		return nil, fmt.Errorf("cpu: process query: %w", err)
	}
	return parseTopProcess(out)
}

func parseTopProcess(out string) (*process, error) {
	var top process
	found := false
	err := scanProcesses(out, false, func(candidate process) {
		if !found || candidate.cpu > top.cpu {
			top, found = candidate, true
		}
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("cpu: no valid processes")
	}
	return &top, nil
}

func scanProcesses(out string, memory bool, accept func(process)) error {
	scanner := bufio.NewScanner(strings.NewReader(out))
	columns := 2
	if memory {
		columns = 3
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) <= columns {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		percent, cpuErr := strconv.ParseFloat(fields[1], 64)
		if pidErr != nil || cpuErr != nil || pid < 0 || !finite(percent) || percent < 0 {
			continue
		}
		var ram float64
		if memory {
			var err error
			ram, err = strconv.ParseFloat(fields[2], 64)
			if err != nil || !finite(ram) || ram < 0 {
				continue
			}
		}
		name := line
		for range columns {
			end := strings.IndexFunc(name, unicode.IsSpace)
			name = strings.TrimSpace(name[end:])
		}
		accept(process{pid: pid, cpu: percent, memory: ram, name: name})
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("cpu: read processes: %w", err)
	}
	return nil
}

func truncateString(value string, maxLen int) string {
	runes := []rune(value)
	if len(runes) > maxLen {
		return string(runes[:maxLen]) + "…"
	}
	return value
}

var _ WentsketchyItem = (*CPUItem)(nil)

func parseProcesses(out string) ([]process, error) {
	var processes []process
	err := scanProcesses(out, true, func(candidate process) { processes = append(processes, candidate) })
	if err != nil {
		return nil, err
	}
	slices.SortFunc(processes, func(a, b process) int {
		if order := cmp.Compare(b.cpu, a.cpu); order != 0 {
			return order
		}
		return cmp.Compare(a.pid, b.pid)
	})
	return processes, nil
}
