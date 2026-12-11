package items

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

func cpuProcessPopup() popupView {
	view := newPopup(cpuItemPercentName, popupPageSize)
	view.keyWidth, view.valueWidth, view.align = 180, 360, "right"
	view.keyFont = "SF Mono:Regular:11.0"
	return view
}

func cpuProcessAction(action string, page int) (string, error) {
	if action == popupPageAction {
		return args.BuildCommand("cpu-processes", action, strconv.Itoa(page))
	}
	return args.BuildCommand("cpu-processes", action)
}

// Processes renders a fresh, read-only snapshot. No process list is cached between callbacks.
func (i CPUItem) Processes(ctx context.Context, bar sketchybar.API, action string, page int) error {
	closeScript, err := cpuProcessAction(popupCloseAction, 0)
	if err != nil {
		return err
	}
	return cpuProcessPopup().load(ctx, bar, withPopupLock, popupLoadRequest{
		action: action, title: "Processes · CPU ↓", closeScript: closeScript,
	}, func(ctx context.Context) (Batches, error) {
		return i.processBatches(ctx, page)
	})
}

func (i CPUItem) processBatches(ctx context.Context, page int) (Batches, error) {
	collectCtx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	out, queryErr := i.command.Run(collectCtx, "ps", "-A", "-r", "-c", "-o", "pid=,%cpu=,%mem=,comm=")
	var processes []process
	if queryErr == nil {
		processes, queryErr = parseProcesses(out)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if queryErr != nil {
		i.logger.WarnContext(ctx, "cpu: process list unavailable", "program", "ps", "operation", "process_list", "error", queryErr)
	}
	return processPage(processes, page, queryErr)
}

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

func processPage(processes []process, page int, queryErr error) (Batches, error) {
	entries := make([]popupEntry, 0, len(processes))
	for _, process := range processes {
		entries = append(entries, popupEntry{
			key: fmt.Sprintf("%7d  %6.1f  %5.1f", process.pid, process.cpu, process.memory), value: process.name,
		})
	}
	message := ""
	if len(processes) == 0 {
		message = "No processes found — Refresh to retry"
	}
	if queryErr != nil {
		message = "Could not load processes — Refresh to retry"
	}
	return cpuProcessPopup().page(popupPage{
		title: fmt.Sprintf("Processes · %d · CPU ↓", len(processes)), message: message,
		header:  popupEntry{key: "    PID    CPU %   MEM %", value: "Process"},
		entries: entries, index: page, action: cpuProcessAction,
	})
}
