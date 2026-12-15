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
	core        herdr.API
	sketchybar  sketchybar.API
	limit       int
	position    sketchybar.Position
	rendered    *herdrRenderState
	pendingInit map[string]bool
}

func NewHerdrItem(core herdr.API, bar sketchybar.API, limit int) *HerdrItem {
	return &HerdrItem{core: core, sketchybar: bar, limit: max(1, limit)}
}

func (item *HerdrItem) Init(_ context.Context, position sketchybar.Position, batches Batches) (Batches, error) {
	item.position = position
	item.rendered = nil
	item.pendingInit = nil
	return item.initItems(position, batches)
}

func (item *HerdrItem) initItems(position sketchybar.Position, batches Batches) (Batches, error) {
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
		return settings.Sketchybar.Palette.Blue
	case "blocked":
		return settings.Sketchybar.Palette.Orange
	case herdrDoneStatus:
		return settings.Sketchybar.Palette.Green
	case herdrErrorStatus:
		return settings.Sketchybar.Palette.Red
	default:
		return settings.Sketchybar.IconColor
	}
}

// Render reads SketchyBar's item inventory under the same lock as popup callbacks.
func (item *HerdrItem) Render(ctx context.Context, agents []herdr.Agent, available bool) error {
	return item.RenderWithInventory(ctx, agents, available, nil)
}

// RenderWithInventory verifies the session and reconciles from the same locked snapshot.
func (item *HerdrItem) RenderWithInventory(
	ctx context.Context, agents []herdr.Agent, available bool, inventory func(context.Context) (query.Bar, error),
) error {
	if inventory == nil {
		inventory = item.barState
	}
	return herdr.WithLock(ctx, func() error {
		bar, err := inventory(ctx)
		if err != nil {
			return err
		}
		if !available {
			agents = nil
		}
		layout := layoutHerdrAgents(agents, item.limit)
		next := &herdrRenderState{
			available: available, overflow: len(layout.overflow),
			entries: make(map[string]herdrBarEntry, len(layout.entries)),
		}
		for _, entry := range layout.entries {
			next.entries[entry.name] = entry
		}
		batches, err := item.renderBatches(layout.entries, next, bar.Items)
		if err != nil {
			return err
		}
		if len(batches) != 0 {
			if err := item.sketchybar.Run(ctx, Flatten(batches...)); err != nil {
				item.invalidateRender(batches)
				return err
			}
		}
		item.rendered = next
		item.pendingInit = nil
		return nil
	})
}

// A partial write can leave a newly added item without its creation properties.
func (item *HerdrItem) invalidateRender(batches Batches) {
	item.rendered = nil
	if item.pendingInit == nil {
		item.pendingInit = make(map[string]bool)
	}
	for _, command := range batches {
		if command[0] == addCommand {
			item.pendingInit[command[2]] = true
		}
	}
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

type herdrRenderState struct {
	entries   map[string]herdrBarEntry
	available bool
	overflow  int
}

func (item *HerdrItem) renderBatches(entries []herdrBarEntry, next *herdrRenderState, existing []string) (Batches, error) {
	batches := removeHerdrItems(existing, next.entries)
	present := make(map[string]bool, len(existing))
	for _, name := range existing {
		present[name] = true
	}

	previous := item.rendered
	// Restore any missing fixed items before applying their presentation.
	fixed := []string{herdrOverflow}
	for _, status := range herdrGroupStatuses() {
		fixed = append(fixed, herdrGroupName(status))
	}
	if !present[herdrAnchor] || item.pendingInit[herdrAnchor] ||
		slices.ContainsFunc(fixed, func(host string) bool { return !item.completeHost(present, host) }) {
		base, err := item.initItems(item.position, nil)
		if err != nil {
			return nil, err
		}
		batches = append(batches, item.missingInit(base, present)...)
		previous = nil
	}
	for _, entry := range entries {
		var err error
		batches, err = item.updateEntry(batches, entry, previous, present)
		if err != nil {
			return nil, err
		}
	}
	batches = collapseHerdrGroups(batches, next.entries, previous)
	if previous == nil || previous.available != next.available || (len(previous.entries) == 0) != (len(entries) == 0) {
		batches = renderHerdrAnchor(batches, next.available, len(entries) == 0)
	}
	if previous == nil || previous.overflow != next.overflow {
		batches = renderHerdrOverflow(batches, next.overflow)
	}
	return orderHerdrEntries(batches, entries, item.position, existing), nil
}

func (item *HerdrItem) updateEntry(
	batches Batches, entry herdrBarEntry, previous *herdrRenderState, present map[string]bool,
) (Batches, error) {
	var old herdrBarEntry
	if previous != nil {
		old = previous.entries[entry.name]
	}
	if !item.completeHost(present, entry.name) && entry.count == 0 {
		base, err := initHerdrPopup(nil, entry.name, item.position, herdrToggle, entry.address)
		if err != nil {
			return nil, err
		}
		base = batch(base, s("--set", entry.name, "width=0"))
		batches = append(batches, item.missingInit(base, present)...)
		old = herdrBarEntry{}
	}
	if entry != old {
		batches = renderHerdrEntry(batches, entry, old)
	}
	return batches, nil
}

func (item *HerdrItem) completeHost(present map[string]bool, host string) bool {
	for _, name := range []string{host, host + ".body", host + ".dismiss", host + ".spacer"} {
		if !present[name] || item.pendingInit[name] {
			return false
		}
	}
	return true
}

// Each initialization batch targets a single item. A failed --add may have created
// the item without configuring it, so replay the remaining operations in that case.
func (item *HerdrItem) missingInit(base Batches, present map[string]bool) Batches {
	var missing Batches
	for _, command := range base {
		name := command[1]
		if command[0] == "--add" {
			name = command[2]
			if present[name] {
				command = command[4:]
			}
		}
		if len(command) > 0 && (!present[name] || item.pendingInit[name]) {
			missing = append(missing, command)
		}
	}
	return missing
}

func renderHerdrAnchor(batches Batches, available, empty bool) Batches {
	label := "No agents"
	if !available {
		label = "Unavailable"
	}
	drawing := drawingOff
	if empty {
		drawing = "on"
	}
	return batch(batches, s("--set", herdrAnchor, "drawing="+drawing, "label="+label,
		"label.drawing=off", "icon.color="+herdrAnchorColor(available)))
}

func renderHerdrOverflow(batches Batches, count int) Batches {
	overflowDrawing := drawingOff
	if count > 0 {
		overflowDrawing = "on"
	}
	batches = batch(batches, s("--set", herdrOverflow, "drawing="+overflowDrawing,
		"label=+"+strconv.Itoa(count), "label.drawing=on", "icon.drawing=off",
		"--set", herdrOverflow+".spacer", "drawing="+overflowDrawing))
	if overflowDrawing == drawingOff {
		batches = herdrPopup(herdrOverflow).close(batches)
	}
	return batches
}

func herdrAnchorColor(available bool) string {
	if !available {
		return settings.Sketchybar.Palette.Red
	}
	return settings.Sketchybar.Aerospace.WorkspaceColor
}

func removeHerdrItems(existing []string, wanted map[string]herdrBarEntry) Batches {
	var batches Batches
	// Remove popup children explicitly before their parents.
	for _, name := range existing {
		if strings.HasPrefix(name, "herdr.agent.") {
			parent := strings.SplitN(name, ".", 4)
			if len(parent) == 4 && parent[3] != "body" && wanted[strings.Join(parent[:3], ".")].name == "" {
				batches = batch(batches, s("--remove", name))
			}
		}
	}
	for _, name := range existing {
		if strings.HasPrefix(name, "herdr.agent.") && strings.HasSuffix(name, ".body") &&
			wanted[strings.TrimSuffix(name, ".body")].name == "" {
			batches = batch(batches, s("--remove", name))
		}
	}
	for _, name := range existing {
		if strings.HasPrefix(name, "herdr.agent.") && strings.Count(name, ".") == 2 && wanted[name].name == "" {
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
