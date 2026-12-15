package items

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
)

// nativeDetailFetches bounds the concurrent Core lookups behind list submenus.
const nativeDetailFetches = 4

// nativeValueLimit keeps long messages and paths from making menus very wide.
const nativeValueLimit = 100

// IsHerdrToggle reports whether a Herdr popup action opens a popup, which a
// native menu can replace. Other actions navigate or close SketchyBar popups.
func IsHerdrToggle(action string) bool {
	return action == herdrToggle || action == herdrToggleList || action == herdrToggleGroup
}

// NativePopup shows agent details, the overflow list, or a status group as a
// native menu. List rows open submenus with each agent's details.
func (item *HerdrItem) NativePopup(ctx context.Context, action, target string) error {
	request, err := parseHerdrPopup(action, target)
	if err != nil {
		return err
	}
	var entries []nativemenu.Item
	if request.isList() {
		entries = item.nativeAgentList(ctx, request)
	} else {
		entries = item.nativeDetails(ctx, request.address)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return showNativeMenu(ctx, item.sketchybar, nativemenu.Menu{Host: request.host, Items: entries},
		[]string{request.host}, popupwatch.Sample)
}

func (item *HerdrItem) nativeDetails(ctx context.Context, address string) []nativemenu.Item {
	terminal, err := item.core.Get(ctx, address)
	if err != nil || !herdrLive(terminal) {
		return []nativemenu.Item{{Title: "Agent details", Header: true}, {Title: "Agent unavailable", Disabled: true}}
	}
	title, rows := herdrDetails(address, terminal)
	return append([]nativemenu.Item{{Title: title, Header: true}}, nativeDetailRows(rows)...)
}

func (item *HerdrItem) nativeAgentList(ctx context.Context, request herdrPopupRequest) []nativemenu.Item {
	agents, err := item.core.List(ctx)
	title, empty := herdrOverflowTitle, "No more agents"
	if request.group != "" {
		title = herdr.Label(request.group) + " agents"
		empty = "No " + strings.ToLower(title)
	}
	entries := []nativemenu.Item{{Title: title, Header: true}}
	if err != nil {
		return append(entries, nativemenu.Item{Title: "Core unavailable", Disabled: true})
	}
	herdr.Sort(agents)
	if request.group == "" {
		agents = layoutHerdrAgents(agents, item.limit).overflow
	} else {
		agents = slices.DeleteFunc(agents, func(agent herdr.Agent) bool { return agent.Status != request.group })
	}
	if len(agents) == 0 {
		return append(entries, nativemenu.Item{Title: empty, Disabled: true})
	}
	details := item.nativeAgentDetails(ctx, agents)
	for index, agent := range agents {
		label := agent.Address + " · " + agent.App + " · " + herdr.Label(agent.Status)
		if agent.Where != "" {
			label += " · " + agent.Where
		}
		entries = append(entries, nativemenu.Item{Title: label, Items: details[index]})
	}
	return entries
}

// nativeAgentDetails looks agents up concurrently. A failed lookup keeps the
// details the list already has.
func (item *HerdrItem) nativeAgentDetails(ctx context.Context, agents []herdr.Agent) [][]nativemenu.Item {
	details := make([][]nativemenu.Item, len(agents))
	slots := make(chan struct{}, nativeDetailFetches)
	var wait sync.WaitGroup
	for index, agent := range agents {
		wait.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				details[index] = nativeDetailRows(herdrListedDetails(agent))
				return
			}
			terminal, err := item.core.Get(ctx, agent.Address)
			if err != nil || !herdrLive(terminal) {
				details[index] = nativeDetailRows(herdrListedDetails(agent))
				return
			}
			_, rows := herdrDetails(agent.Address, terminal)
			details[index] = nativeDetailRows(rows)
		})
	}
	wait.Wait()
	return details
}

// nativeDetailRows aligns labels and values; details are informational.
func nativeDetailRows(rows [][2]string) []nativemenu.Item {
	width := 0
	for _, row := range rows {
		width = max(width, len(row[0]))
	}
	var entries []nativemenu.Item
	for _, row := range rows {
		if row[1] == "" {
			continue
		}
		entries = append(entries, nativemenu.Item{Monospace: true,
			Title: fmt.Sprintf("%-*s  %s", width, row[0], nativeValue(row[1]))})
	}
	return entries
}

func nativeValue(value string) string {
	value = cleanPopupText(value)
	if runes := []rune(value); len(runes) > nativeValueLimit {
		return string(runes[:nativeValueLimit-1]) + "…"
	}
	return value
}

// NativeHelp shows every binding in one scrollable menu, grouped by mode.
func (item AerospaceItem) NativeHelp(ctx context.Context) error {
	if !item.helpEnabled {
		return nil
	}
	bindings, err := item.aerospace.Bindings(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		item.logger.WarnContext(ctx, "aerospace: could not load help bindings", "operation", "bindings", "error", err)
	}
	return showNativeMenu(ctx, item.sketchybar, nativemenu.Menu{Host: aerospaceHelpName, Items: helpItems(bindings, err)},
		[]string{aerospaceHelpName}, popupwatch.Sample)
}

func helpItems(bindings []aerospace.Binding, queryErr error) []nativemenu.Item {
	if queryErr != nil {
		return []nativemenu.Item{{Title: helpTitle, Header: true},
			{Title: "Could not load bindings", Disabled: true}}
	}
	if len(bindings) == 0 {
		return []nativemenu.Item{{Title: helpTitle, Header: true},
			{Title: "No AeroSpace bindings configured", Disabled: true}}
	}
	width := 0
	for _, binding := range bindings {
		width = max(width, len([]rune(binding.Shortcut)))
	}
	var entries []nativemenu.Item
	mode := ""
	for index, binding := range bindings {
		if index == 0 || binding.Mode != mode {
			if index > 0 {
				entries = append(entries, nativemenu.Item{Separator: true})
			}
			mode = binding.Mode
			entries = append(entries, nativemenu.Item{Title: "Mode: " + mode, Header: true})
		}
		shortcut := binding.Shortcut + strings.Repeat(" ", width-len([]rune(binding.Shortcut)))
		entries = append(entries, nativemenu.Item{Monospace: true,
			Title: shortcut + "  " + nativeValue(strings.Join(strings.Fields(binding.Command), " "))})
	}
	return entries
}
