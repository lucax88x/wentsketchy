package items

import (
	"context"
	"encoding/base64"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
)

const herdrAnchor = "herdr"
const herdrOverflow = "herdr.overflow"
const herdrBot = "󰚩"
const herdrPageSize = 10
const herdrToggle = "toggle"

type HerdrItem struct {
	core       herdr.API
	sketchybar sketchybar.API
	limit      int
	position   sketchybar.Position
}

func NewHerdrItem(core herdr.API, bar sketchybar.API, limit int) *HerdrItem {
	return &HerdrItem{core: core, sketchybar: bar, limit: max(1, limit)}
}

func (item *HerdrItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	item.position = position
	batches = batch(batches, s("--add", "item", herdrAnchor, position,
		"--set", herdrAnchor, "display="+displayActive, "icon="+herdrBot, "label=Loading", "label.drawing=off",
		"icon.padding_left=6", "icon.padding_right=6", "updates=off", "script=", "click_script="))
	batches = batch(batches, m(s("--set", herdrAnchor), widgetPadding().ToArgs(nil)))
	for _, status := range herdrGroupStatuses() {
		var err error
		batches, err = initHerdrPopup(batches, herdrGroupName(status), position, herdrToggleGroup, status)
		if err != nil {
			return nil, err
		}
		batches = batch(batches, s("--set", herdrGroupName(status), "drawing=on", "width=0",
			"icon.drawing=off", "label.drawing=off", "background.drawing=off", "padding_right=0"))
	}
	return initHerdrPopup(batches, herdrOverflow, position, herdrToggleList, "0")
}

// Update callbacks do not query Core; the start loop owns agent reconciliation.
func (item *HerdrItem) Update(
	_ context.Context, batches Batches, _ sketchybar.Position, _ *args.In,
) (Batches, error) {
	return batches, nil
}

func herdrName(address string) string {
	return "herdr.agent." + base64.RawURLEncoding.EncodeToString([]byte(address))
}

func herdrScript(action, target string) (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
	return "exec " + quote(path) + " herdr-popup " + quote(action) + " " + quote(target), nil
}

func herdrColor(status string) string {
	switch status {
	case "working":
		return colors.Blue
	case "blocked":
		return colors.Orange
	case herdrDoneStatus:
		return colors.Green
	case herdrErrorStatus:
		return colors.Red
	default:
		return settings.Sketchybar.IconColor
	}
}

// Render reads SketchyBar's item inventory under the same lock as popup callbacks.
func (item *HerdrItem) Render(ctx context.Context, agents []herdr.Agent, available bool) error {
	return herdr.WithLock(ctx, func() error {
		bar, err := item.barState(ctx)
		if err != nil {
			return err
		}
		batches, err := item.renderBatches(agents, available, bar.Items)
		if err != nil {
			return err
		}
		return item.sketchybar.Run(ctx, Flatten(batches...))
	})
}

// SketchyBar can briefly return an empty query response while initializing items.
func (item *HerdrItem) barState(ctx context.Context) (query.Bar, error) {
	var bar query.Bar
	var err error
	for attempt := range 4 {
		bar, err = item.sketchybar.QueryBar(ctx)
		if err == nil || attempt == 3 {
			return bar, err
		}
		select {
		case <-ctx.Done():
			return bar, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	return bar, err
}

func (item *HerdrItem) renderBatches(agents []herdr.Agent, available bool, existing []string) (Batches, error) {
	if !available {
		agents = nil
	}
	layout := layoutHerdrAgents(agents, item.limit)
	wanted := make(map[string]bool, len(layout.entries))
	for _, entry := range layout.entries {
		wanted[entry.name] = true
	}
	batches := removeHerdrItems(existing, wanted)
	for _, entry := range layout.entries {
		if !slices.Contains(existing, entry.name) {
			var err error
			action, target := herdrToggle, entry.address
			if entry.count > 0 {
				action, target = herdrToggleGroup, entry.status
			}
			batches, err = initHerdrPopup(batches, entry.name, item.position, action, target)
			if err != nil {
				return nil, err
			}
			batches = batch(batches, s("--set", entry.name, "width=0"))
		}
		batches = renderHerdrEntry(batches, entry)
	}
	batches = collapseHerdrGroups(batches, layout.entries)
	label := "No agents"
	if !available {
		label = "Unavailable"
	}
	drawing := drawingOff
	if len(agents) == 0 {
		drawing = "on"
	}
	batches = batch(batches, s("--set", herdrAnchor, "drawing="+drawing, "label="+label,
		"label.drawing=off", "icon.color="+herdrAnchorColor(available)))
	overflowDrawing := drawingOff
	if len(layout.overflow) > 0 {
		overflowDrawing = "on"
	}
	batches = batch(batches, s("--set", herdrOverflow, "drawing="+overflowDrawing,
		"label=+"+strconv.Itoa(len(layout.overflow)), "label.drawing=on", "icon.drawing=off",
		"--set", herdrOverflow+".spacer", "drawing="+overflowDrawing))
	if overflowDrawing == drawingOff {
		batches = herdrPopup(herdrOverflow).close(batches)
	}
	return orderHerdrEntries(batches, layout.entries, item.position), nil
}

func herdrAnchorColor(available bool) string {
	if !available {
		return colors.Red
	}
	return settings.Sketchybar.Aerospace.WorkspaceColor
}

func removeHerdrItems(existing []string, wanted map[string]bool) Batches {
	var batches Batches
	// Remove popup children explicitly before their parents.
	for _, name := range existing {
		if strings.HasPrefix(name, "herdr.agent.") {
			parent := strings.SplitN(name, ".", 4)
			if len(parent) == 4 && parent[3] != "body" && !wanted[strings.Join(parent[:3], ".")] {
				batches = batch(batches, s("--remove", name))
			}
		}
	}
	for _, name := range existing {
		if strings.HasPrefix(name, "herdr.agent.") && strings.HasSuffix(name, ".body") &&
			!wanted[strings.TrimSuffix(name, ".body")] {
			batches = batch(batches, s("--remove", name))
		}
	}
	for _, name := range existing {
		if strings.HasPrefix(name, "herdr.agent.") && strings.Count(name, ".") == 2 && !wanted[name] {
			batches = batch(batches, s("--remove", name))
		}
	}
	return batches
}

func initHerdrPopup(batches Batches, name string, position sketchybar.Position, action, target string) (Batches, error) {
	script, err := herdrScript(action, target)
	if err != nil {
		return nil, err
	}
	batches = batch(batches, s("--add", "item", name, position, "--set", name,
		"display="+displayActive, "drawing=off", "icon="+herdrBot, "updates=off", "script=", "click_script="+script,
		"icon.padding_left=6", "icon.padding_right=6", "label.padding_right=0", "padding_left=0", "padding_right=0",
	))
	batches = initWidgetSpacer(batches, name+".spacer", position, drawingOff)
	return herdrPopup(name).init(batches), nil
}

func herdrPopup(host string) popupView {
	view := newPopup(host, herdrPageSize)
	view.keyWidth, view.valueWidth = 100, 420
	return view
}

func popupRow(batches Batches, host, row, title, value string) Batches {
	return herdrPopup(host).row(batches, row, popupEntry{key: title, value: value})
}

var _ WentsketchyItem = (*HerdrItem)(nil)
