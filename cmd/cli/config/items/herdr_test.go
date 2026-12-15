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

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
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

func (bar *agentBar) MenuScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*agentBar) ItemBounds(context.Context, string) ([]popupwatch.Rect, error) { return nil, nil }

func (bar *agentBar) QueryBar(context.Context) (query.Bar, error) {
	return query.Bar{Items: slices.Clone(bar.items)}, nil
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
	require.NoError(t, item.Render(t.Context(), nil, true))
	for _, status := range []string{"idle", "done", "error"} {
		require.Equal(t, "0", bar.props["herdr.group."+status]["width"])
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
