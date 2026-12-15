package items_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/stretchr/testify/require"
)

type agentCore struct {
	herdr.API
	agents   []herdr.Agent
	terminal herdr.Terminal
	err      error
	calls    atomic.Int64
	before   func(context.Context)
}

func (core *agentCore) List(ctx context.Context) ([]herdr.Agent, error) {
	core.calls.Add(1)
	if core.before != nil {
		core.before(ctx)
	}
	return slices.Clone(core.agents), core.err
}

func (core *agentCore) Get(ctx context.Context, _ string) (herdr.Terminal, error) {
	core.calls.Add(1)
	if core.before != nil {
		core.before(ctx)
	}
	return core.terminal, core.err
}

// agentBar checks generated batches against an item inventory, including popup children.
type agentBar struct {
	writes int
	last   []string
	items  []string
	props  map[string]map[string]string
}

func (bar *agentBar) PopupWatchScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*agentBar) ItemBounds(context.Context, string) ([]popupwatch.Rect, error) { return nil, nil }

func (bar *agentBar) QueryBar(context.Context) (query.Bar, error) {
	return query.Bar{Items: slices.Clone(bar.items)}, nil
}

func (bar *agentBar) PopupVisible(_ context.Context, name string) (bool, error) {
	return bar.props[name]["popup.drawing"] == "on", nil
}

func (bar *agentBar) PopupToken(_ context.Context, name string) (string, error) {
	return strings.TrimPrefix(bar.props[name+".body"]["script"], ": "), nil
}

func (bar *agentBar) Run(_ context.Context, argv []string) error {
	bar.writes++
	bar.last = slices.Clone(argv)
	for index := 0; index < len(argv); {
		switch argv[index] {
		case "--animate", "--subscribe":
			index += 3
		case "--add":
			name := argv[index+2]
			if slices.Contains(bar.items, name) {
				return fmt.Errorf("duplicate item %s", name)
			}
			bar.items = append(bar.items, name)
			bar.props[name] = make(map[string]string)
			index += 4
		case "--set":
			name := argv[index+1]
			index += 2
			for index < len(argv) && !strings.HasPrefix(argv[index], "--") {
				if err := bar.set(name, argv[index]); err != nil {
					return err
				}
				index++
			}
		case "--remove":
			name := argv[index+1]
			at := slices.Index(bar.items, name)
			if at < 0 {
				return fmt.Errorf("remove missing item %s", name)
			}
			bar.items = slices.Delete(bar.items, at, at+1)
			delete(bar.props, name)
			index += 2
		case "--move":
			name, anchor := argv[index+1], argv[index+3]
			if err := bar.move(name, anchor); err != nil {
				return err
			}
			index += 4
		default:
			return fmt.Errorf("unexpected command %s", argv[index])
		}
	}
	return nil
}

func (bar *agentBar) move(name, anchor string) error {
	at := slices.Index(bar.items, name)
	if at < 0 || !slices.Contains(bar.items, anchor) {
		return errors.New("move refers to missing item")
	}
	bar.items = slices.Delete(bar.items, at, at+1)
	at = slices.Index(bar.items, anchor)
	bar.items = slices.Insert(bar.items, at, name)
	return nil
}

func (bar *agentBar) set(name, property string) error {
	if !slices.Contains(bar.items, name) {
		return fmt.Errorf("missing item %s", name)
	}
	key, value, ok := strings.Cut(property, "=")
	if !ok {
		return fmt.Errorf("invalid property %s", property)
	}
	bar.props[name][key] = value
	return nil
}

func agentItemName(address string) string {
	return "herdr.agent." + base64.RawURLEncoding.EncodeToString([]byte(address))
}

func setupAgentItem(t *testing.T, core *agentCore, limit int) (*items.HerdrItem, *agentBar) {
	t.Helper()
	return setupAgentItemAt(t, core, limit, sketchybar.PositionRight)
}

func setupAgentItemAt(t *testing.T, core *agentCore, limit int, position sketchybar.Position) (*items.HerdrItem, *agentBar) {
	t.Helper()
	bar := &agentBar{props: make(map[string]map[string]string)}
	item := items.NewHerdrItem(core, bar, limit)
	batches, err := item.Init(t.Context(), position, nil)
	require.NoError(t, err)
	require.NoError(t, bar.Run(t.Context(), items.Flatten(batches...)))
	return item, bar
}

func TestUnitHerdrRenderDelta(t *testing.T) {
	item, bar := setupAgentItem(t, &agentCore{}, 2)
	agents := []herdr.Agent{{Address: "a", Status: "working"}}
	require.NoError(t, item.Render(t.Context(), agents, true))
	writes := bar.writes
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Equal(t, writes, bar.writes)
	agents[0].Status = "blocked"
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.NotContains(t, bar.last, "--move")
	require.NotContains(t, bar.last, "--animate")
	name := agentItemName("a") + ".spacer"
	idx := slices.Index(bar.items, name)
	bar.items = slices.Delete(bar.items, idx, idx+1)
	delete(bar.props, name)
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Equal(t, "on", bar.props[name]["drawing"])
	require.Contains(t, bar.last, "--move")
	writes = bar.writes
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Equal(t, writes, bar.writes)
}

type partialCreateBar struct {
	*agentBar
	fail bool
}

func (bar *partialCreateBar) Run(ctx context.Context, args []string) error {
	if bar.fail {
		bar.fail = false
		// SketchyBar created the host, then failed before applying its click script.
		if len(args) < 4 || args[0] != "--add" {
			return errors.New("expected a new agent")
		}
		if err := bar.agentBar.Run(ctx, args[:4]); err != nil {
			return err
		}
		return errors.New("interrupted creation")
	}
	return bar.agentBar.Run(ctx, args)
}

func TestUnitHerdrRetriesPartialCreation(t *testing.T) {
	_, base := setupAgentItem(t, &agentCore{}, 2)
	bar := &partialCreateBar{agentBar: base, fail: true}
	item := items.NewHerdrItem(&agentCore{}, bar, 2)
	_, err := item.Init(t.Context(), sketchybar.PositionRight, nil)
	require.NoError(t, err)
	agents := []herdr.Agent{{Address: "a", Status: "working"}}
	require.ErrorContains(t, item.Render(t.Context(), agents, true), "interrupted creation")
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Contains(t, bar.props[agentItemName("a")]["click_script"], "herdr-popup")
	writes := bar.writes
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Equal(t, writes, bar.writes)
}

func TestUnitHerdrRendering(t *testing.T) {
	core := &agentCore{}
	item, bar := setupAgentItem(t, core, 2)
	agents := []herdr.Agent{
		{Address: "t1", Status: "working"},
		{Address: "fedora/t1", Status: "blocked"},
		{Address: "t2", Status: "done"},
		{Address: "t3", Status: "done"},
		{Address: "t4", Status: "idle"},
		{Address: "t5", Status: "idle"},
		{Address: "t6", Status: "error"},
		{Address: "t7", Status: "working"},
	}
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Equal(t, "off", bar.props["herdr"]["drawing"])
	require.Equal(t, "+1", bar.props["herdr.overflow"]["label"])
	require.NotContains(t, bar.items, agentItemName("fedora/t1"))
	require.Equal(t, "2", bar.props["herdr.group.done"]["label"])
	require.Equal(t, "2", bar.props["herdr.group.idle"]["label"])
	require.Equal(t, "1", bar.props["herdr.group.error"]["label"])
	require.Equal(t, colors.Green, bar.props["herdr.group.done"]["icon.color"])
	require.Equal(t, colors.Red, bar.props["herdr.group.error"]["icon.color"])
	require.Contains(t, bar.items, agentItemName("t1"))
	require.NotContains(t, bar.items, agentItemName("t2"))
	require.Contains(t, bar.items, agentItemName("t7"))
	// Reconciliation reuses existing items, and live statuses replace exited agents.
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.NoError(t, item.Render(t.Context(), []herdr.Agent{agents[0]}, true))
	require.Contains(t, bar.items, agentItemName("t1"))
	require.NotContains(t, bar.items, agentItemName("fedora/t1"))
	for _, name := range bar.items {
		require.False(t, strings.HasPrefix(name, agentItemName("fedora/t1")+"."))
	}
	require.Equal(t, colors.Blue, bar.props[agentItemName("t1")]["icon.color"])
	require.Equal(t, "0", bar.props["herdr.group.done"]["width"])
	// Returning to idle replaces the individual icon with a counted group.
	require.NoError(t, item.Render(t.Context(), []herdr.Agent{{Address: "t1", Status: "idle"}}, true))
	require.NotContains(t, bar.items, agentItemName("t1"))
	require.Equal(t, "1", bar.props["herdr.group.idle"]["label"])
	require.Equal(t, "42", bar.props["herdr.group.idle"]["width"])
	require.NoError(t, item.Render(t.Context(), nil, false))
	require.Equal(t, "Unavailable", bar.props["herdr"]["label"])
	require.NoError(t, item.Render(t.Context(), nil, true))
	require.Equal(t, "No agents", bar.props["herdr"]["label"])
	require.Equal(t, "on", bar.props["herdr"]["drawing"])
}

func visibleHerdrOrder(bar *agentBar, position sketchybar.Position) []string {
	names := make([]string, 0)
	for _, name := range bar.items {
		if bar.props[name]["drawing"] == "on" && bar.props[name]["width"] != "0" && !strings.HasSuffix(name, ".spacer") {
			names = append(names, name)
		}
	}
	if position == sketchybar.PositionRight || position == sketchybar.PositionLeftNotch {
		slices.Reverse(names)
	}
	return names
}

func TestUnitHerdrDisplayOrderAcrossPositions(t *testing.T) {
	for _, position := range []sketchybar.Position{
		sketchybar.PositionLeft, sketchybar.PositionCenter, sketchybar.PositionRight,
		sketchybar.PositionLeftNotch, sketchybar.PositionRightNotch,
	} {
		t.Run(position, func(t *testing.T) {
			item, bar := setupAgentItemAt(t, &agentCore{}, 6, position)
			agents := []herdr.Agent{
				{Address: "idle", Status: "idle"}, {Address: "error", Status: "error"},
				{Address: "done-b", Status: "done"}, {Address: "done-a", Status: "done"},
				{Address: "work-b", Status: "working"}, {Address: "work-a", Status: "working"},
				{Address: "wait-b", Status: "blocked"}, {Address: "wait-a", Status: "blocked"},
				{Address: "unknown-c", Status: "future"}, {Address: "unknown-b", Status: "future"},
				{Address: "unknown-a", Status: "future"},
			}
			want := []string{
				agentItemName("work-a"), agentItemName("work-b"),
				agentItemName("wait-a"), agentItemName("wait-b"),
				agentItemName("unknown-a"), agentItemName("unknown-b"),
				"herdr.group.done", "herdr.group.error", "herdr.group.idle", "herdr.overflow",
			}
			for range 2 {
				require.NoError(t, item.Render(t.Context(), agents, true))
				require.Equal(t, want, visibleHerdrOrder(bar, position))
				require.Equal(t, "2", bar.props["herdr.group.done"]["label"])
				require.Equal(t, "+1", bar.props["herdr.overflow"]["label"])
				require.Equal(t, colors.Orange, bar.props[agentItemName("wait-a")]["icon.color"])
				slices.Reverse(agents)
			}
			// Missing groups and transitions in both directions must preserve the order.
			for _, status := range []string{"done", "error", "idle", "working"} {
				agents = []herdr.Agent{
					{Address: "work-b", Status: "working"}, {Address: "work-a", Status: status},
				}
				want = []string{agentItemName("work-b"), "herdr.group." + status}
				if status == "working" {
					want = []string{agentItemName("work-a"), agentItemName("work-b")}
				}
				require.NoError(t, item.Render(t.Context(), agents, true))
				require.Equal(t, want, visibleHerdrOrder(bar, position))
				require.Equal(t, "off", bar.props["herdr.overflow"]["drawing"])
			}
		})
	}
}

func TestUnitHerdrWorkingAgentsTakeIndividualSlots(t *testing.T) {
	item, bar := setupAgentItem(t, &agentCore{}, 1)
	agents := []herdr.Agent{
		{Address: "wait", Status: "blocked"}, {Address: "unknown", Status: "future"},
		{Address: "work-b", Status: "working"}, {Address: "work-a", Status: "working"},
		{Address: "done", Status: "done"},
	}
	require.NoError(t, item.Render(t.Context(), agents, true))
	require.Equal(t, []string{agentItemName("work-a"), "herdr.group.done", "herdr.overflow"},
		visibleHerdrOrder(bar, sketchybar.PositionRight))
	require.Equal(t, "+3", bar.props["herdr.overflow"]["label"])
	core := &agentCore{agents: agents}
	// A fresh popup callback must select the same overflow as the renderer.
	callback := items.NewHerdrItem(core, bar, 1)
	require.NoError(t, callback.Popup(t.Context(), "list", "0"))
	for index, address := range []string{"work-b", "wait", "unknown"} {
		require.Contains(t, bar.props[fmt.Sprintf("herdr.overflow.row.%d", index)]["label"], address)
	}
}

func TestUnitHerdrPopupDetailsAndRapidToggles(t *testing.T) {
	core := &agentCore{terminal: herdr.Terminal{
		Address: "fedora/t1", State: "live", Title: "Review café\nbranch", Cwd: "/old",
		Labels:     map[string]string{"where": "repo / review"},
		Status:     &herdr.Status{State: "blocked", App: "codex", Kind: "permission", Msg: "Run tests?"},
		Foreground: &herdr.Foreground{Cwd: "/current"},
	}}
	item, bar := setupAgentItem(t, core, 6)
	require.NoError(t, item.Render(t.Context(), []herdr.Agent{core.terminal.Agent()}, true))
	host := agentItemName("fedora/t1")
	require.NoError(t, item.Popup(t.Context(), "toggle", "fedora/t1"))
	require.Equal(t, "on", bar.props[host]["popup.drawing"])
	require.Equal(t, "fedora", bar.props[host+".row.2"]["label"])
	require.Equal(t, "/current", bar.props[host+".row.4"]["label"])
	require.Equal(t, "Review café branch", bar.props[host+".row.6"]["label"])
	// Concurrent callback processes must serialize visibility queries and toggles.
	errs := make(chan error, 8)
	for range 8 {
		go func() { errs <- item.Popup(t.Context(), "toggle", "fedora/t1") }()
	}
	for range 8 {
		require.NoError(t, <-errs)
	}
	require.Equal(t, "on", bar.props[host]["popup.drawing"])
	require.NoError(t, item.Popup(t.Context(), "close", "fedora/t1"))
	core.err = errors.New("gone")
	require.NoError(t, item.Popup(t.Context(), "toggle", "fedora/t1"))
	require.Equal(t, "Agent details", bar.props[host+".title"]["label"])
	require.Contains(t, bar.props[host+".header"]["label"], "unavailable")
	require.NoError(t, item.Render(t.Context(), nil, true))
	require.NoError(t, item.Popup(t.Context(), "toggle", "fedora/t1"))
}

func TestUnitHerdrOverflowPaginationAndDetails(t *testing.T) {
	core := &agentCore{}
	for index := range 24 {
		core.agents = append(core.agents, herdr.Agent{Address: fmt.Sprintf("t%02d", index), App: "codex", Status: "working"})
	}
	item, bar := setupAgentItem(t, core, 2)
	require.NoError(t, item.Render(t.Context(), core.agents, true))
	require.NoError(t, item.Popup(t.Context(), "toggle-list", "0"))
	require.Contains(t, bar.props["herdr.overflow.title"]["label"], "1/3")
	require.Contains(t, bar.props["herdr.overflow.row.0"]["label"], "t02")
	require.NoError(t, item.Popup(t.Context(), "list", "999"))
	require.Contains(t, bar.props["herdr.overflow.title"]["label"], "3/3")
	require.Equal(t, "on", bar.props["herdr.overflow.row.2"]["drawing"], "blank rows keep the page height")
	require.Empty(t, bar.props["herdr.overflow.row.2"]["label"])
	require.Equal(t, "off", bar.props["herdr.overflow.next"]["drawing"])
	core.terminal = herdr.Terminal{Address: "t23", State: "live", Status: &herdr.Status{App: "codex", State: "idle"}}
	require.NoError(t, item.Popup(t.Context(), "details", "t23"))
	require.Equal(t, icons.Back, bar.props["herdr.overflow.previous"]["icon"])
	require.Empty(t, bar.props["herdr.overflow.previous"]["label"])
	require.Empty(t, bar.props["herdr.overflow.row.0"]["click_script"])
	require.NoError(t, item.Popup(t.Context(), "list", "1"))
	require.Equal(t, icons.Previous, bar.props["herdr.overflow.previous"]["icon"])
	require.Equal(t, icons.Next, bar.props["herdr.overflow.next"]["icon"])
	core.err = errors.New("offline")
	require.NoError(t, item.Popup(t.Context(), "list", "1"))
	require.Equal(t, "More Herdr agents", bar.props["herdr.overflow.title"]["label"])
	require.Contains(t, bar.props["herdr.overflow.header"]["label"], "Core unavailable")
	require.Equal(t, icons.Refresh, bar.props["herdr.overflow.refresh"]["icon"])
	require.Equal(t, "off", bar.props["herdr.overflow.previous"]["drawing"])
	core.err = nil
	require.NoError(t, item.Popup(t.Context(), "list", "0"))
	require.Equal(t, "off", bar.props["herdr.overflow.header"]["drawing"])
	require.Equal(t, icons.Next, bar.props["herdr.overflow.next"]["icon"])
	core.agents = nil
	require.NoError(t, item.Popup(t.Context(), "list", "2"))
	require.Equal(t, "More Herdr agents", bar.props["herdr.overflow.title"]["label"])
	require.Equal(t, "No more agents", bar.props["herdr.overflow.header"]["label"])
}

func TestUnitHerdrStatusGroups(t *testing.T) {
	core := &agentCore{agents: []herdr.Agent{
		{Address: "working", Status: "working"},
		{Address: "done", Status: "done"},
		{Address: "error", Status: "error"},
	}}
	for index := range 12 {
		core.agents = append(core.agents, herdr.Agent{Address: fmt.Sprintf("idle%02d", index), App: "codex", Status: "idle"})
	}
	item, bar := setupAgentItem(t, core, 1)
	require.NoError(t, item.Render(t.Context(), core.agents, true))
	require.Equal(t, "12", bar.props["herdr.group.idle"]["label"])
	require.Equal(t, "50", bar.props["herdr.group.idle"]["width"])
	require.Equal(t, "off", bar.props["herdr.overflow"]["drawing"])
	require.Contains(t, bar.items, agentItemName("working"))
	require.NoError(t, item.Popup(t.Context(), "toggle-group", "idle"))
	require.Equal(t, "on", bar.props["herdr.group.idle"]["popup.drawing"])
	require.Contains(t, bar.props["herdr.group.idle.title"]["label"], "Ready agents")
	require.Contains(t, bar.props["herdr.group.idle.title"]["label"], "1/2")
	require.Contains(t, bar.props["herdr.group.idle.row.0"]["label"], "idle00")
	require.Contains(t, bar.props["herdr.group.idle.row.0"]["click_script"], "group-details")
	require.NoError(t, item.Popup(t.Context(), "group", "idle:1"))
	require.Contains(t, bar.props["herdr.group.idle.row.0"]["label"], "idle10")
	require.Equal(t, "on", bar.props["herdr.group.idle.row.2"]["drawing"], "blank rows keep the page height")
	require.Empty(t, bar.props["herdr.group.idle.row.2"]["label"])
	core.terminal = herdr.Terminal{Address: "idle10", State: "live", Status: &herdr.Status{App: "codex", State: "idle"}}
	require.NoError(t, item.Popup(t.Context(), "group-details", "idle:idle10"))
	require.Equal(t, "Ready (idle)", bar.props["herdr.group.idle.row.5"]["label"])
	require.Contains(t, bar.props["herdr.group.idle.previous"]["click_script"], "idle:0")
	require.Equal(t, icons.Back, bar.props["herdr.group.idle.previous"]["icon"])
	require.NoError(t, item.Popup(t.Context(), "close", "group:idle"))
	require.Equal(t, "off", bar.props["herdr.group.idle"]["popup.drawing"])
	for _, status := range []string{"done", "error"} {
		require.NoError(t, item.Popup(t.Context(), "toggle-group", status))
		require.Contains(t, bar.props["herdr.group."+status+".row.0"]["label"], status)
	}
	for _, target := range []string{"working:0", ":0", "idle:nope"} {
		require.Error(t, item.Popup(t.Context(), "group", target))
	}
	require.NoError(t, item.Render(t.Context(), nil, true))
	for _, status := range []string{"idle", "done", "error"} {
		require.Equal(t, "0", bar.props["herdr.group."+status]["width"])
		require.Equal(t, "off", bar.props["herdr.group."+status]["popup.drawing"])
	}
}

func TestUnitHerdrCallbackQuoting(t *testing.T) {
	address := "remote/t'$(false); café"
	core := &agentCore{}
	item, bar := setupAgentItem(t, core, 6)
	require.NoError(t, item.Render(t.Context(), []herdr.Agent{{Address: address, Status: "working"}}, true))
	script := bar.props[agentItemName(address)]["click_script"]
	// Replace the executable with printf, keeping exactly the generated argument quoting.
	start := strings.Index(script, " herdr-popup ")
	require.Positive(t, start)
	out, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", "printf '%s\\n'"+script[start:]).Output()
	require.NoError(t, err)
	require.Equal(t, "herdr-popup\ntoggle\n"+address+"\n", string(out))
}

func requireHerdrDismissal(t *testing.T, bar *agentBar, host string, enabled bool) {
	t.Helper()
	listener := bar.props[host+".dismiss"]
	require.Equal(t, "off", listener["drawing"])
	require.Equal(t, "0", listener["update_freq"])
	if enabled {
		require.Equal(t, "on", listener["updates"])
		require.Contains(t, listener["script"], bar.props[host+".close"]["click_script"])
		require.NotEmpty(t, bar.props[host+".close"]["click_script"])
	} else {
		require.Equal(t, "off", listener["updates"])
		require.Empty(t, listener["script"])
	}
}

func TestUnitHerdrDismissalLifecycle(t *testing.T) {
	core := &agentCore{agents: []herdr.Agent{
		{Address: "a", Status: "working"}, {Address: "b", Status: "working"},
		{Address: "idle", Status: "idle"},
	}}
	item, bar := setupAgentItem(t, core, 1)
	require.NoError(t, item.Render(t.Context(), core.agents, true))
	host := agentItemName("a")
	requireHerdrDismissal(t, bar, host, false)
	require.NoError(t, item.Popup(t.Context(), "toggle", "a"))
	requireHerdrDismissal(t, bar, host, true)
	calls := core.calls.Load()
	require.NoError(t, item.Popup(t.Context(), "close", "a"))
	require.Equal(t, calls, core.calls.Load(), "dismissal must not query Core")
	requireHerdrDismissal(t, bar, host, false)
	require.NoError(t, item.Popup(t.Context(), "toggle", "a"))
	requireHerdrDismissal(t, bar, host, true)
	require.NoError(t, item.Popup(t.Context(), "toggle-list", "0"))
	requireHerdrDismissal(t, bar, host, false)
	requireHerdrDismissal(t, bar, "herdr.overflow", true)
	require.NoError(t, item.Popup(t.Context(), "list", "1"))
	requireHerdrDismissal(t, bar, "herdr.overflow", true)
	require.NoError(t, item.Popup(t.Context(), "details", "b"))
	requireHerdrDismissal(t, bar, "herdr.overflow", true)
	require.NoError(t, item.Render(t.Context(), core.agents[:1], true))
	requireHerdrDismissal(t, bar, "herdr.overflow", false)
	require.NoError(t, item.Render(t.Context(), core.agents, true))
	require.NoError(t, item.Popup(t.Context(), "toggle-group", "idle"))
	requireHerdrDismissal(t, bar, "herdr.group.idle", true)
	require.NoError(t, item.Render(t.Context(), core.agents[:2], true))
	requireHerdrDismissal(t, bar, "herdr.group.idle", false)
	require.NoError(t, item.Popup(t.Context(), "toggle", "a"))
	requireHerdrDismissal(t, bar, host, true)
	require.NoError(t, item.Render(t.Context(), nil, true))
	for _, name := range bar.items {
		require.False(t, strings.HasPrefix(name, host+"."))
	}
	require.NotContains(t, bar.props, host+".dismiss")
	require.NoError(t, item.Popup(t.Context(), "close", "a"))
	require.NoError(t, item.Render(t.Context(), core.agents, true))
	requireHerdrDismissal(t, bar, host, false)
}

func TestUnitHerdrLoadingSurvivesReconciliation(t *testing.T) {
	for _, status := range []string{"idle", "working"} {
		t.Run(status, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			core := &agentCore{agents: []herdr.Agent{{Address: "loading", Status: status}},
				terminal: herdr.Terminal{Address: "loading", State: "live", Status: &herdr.Status{State: status}}}
			item, bar := setupAgentItem(t, core, 1)
			require.NoError(t, item.Render(ctx, core.agents, true))
			host, action, target := agentItemName("loading"), "toggle", "loading"
			if status == "idle" {
				host, action, target = "herdr.group.idle", "toggle-group", "idle"
			}
			started, release, result := make(chan struct{}, 1), make(chan struct{}), make(chan error, 1)
			core.before = func(ctx context.Context) {
				started <- struct{}{}
				select {
				case <-release:
				case <-ctx.Done():
				}
			}
			go func() { result <- item.Popup(ctx, action, target) }()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("Core lookup did not start")
			}
			// The callback holds the lock until the slow lookup's loading frame is visible.
			var message string
			require.NoError(t, herdr.WithLock(t.Context(), func() error {
				message = bar.props[host+".header"]["label"]
				return nil
			}))
			require.Equal(t, "Loading…", message)
			reconcileCtx, stop := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer stop()
			require.NoError(t, item.Render(reconcileCtx, nil, true), "reconciliation must not wait for Core lookup")
			close(release)
			select {
			case err := <-result:
				require.NoError(t, err)
			case <-time.After(2 * time.Second):
				t.Fatal("loading callback did not finish")
			}
			if status == "idle" {
				require.Equal(t, "off", bar.props[host]["popup.drawing"])
			} else {
				require.NotContains(t, bar.items, host)
			}
		})
	}
}
