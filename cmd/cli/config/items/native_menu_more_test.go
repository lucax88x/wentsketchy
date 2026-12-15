//nolint:testpackage // Verify native Herdr and AeroSpace rows without a helper or Core.
package items

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/stretchr/testify/require"
)

type nativeCore struct {
	herdr.API
	agents  []herdr.Agent
	listErr error
	missing string
	gets    atomic.Int64
}

func (core *nativeCore) List(context.Context) ([]herdr.Agent, error) {
	return append([]herdr.Agent(nil), core.agents...), core.listErr
}

func (core *nativeCore) Get(_ context.Context, address string) (herdr.Terminal, error) {
	core.gets.Add(1)
	if address == core.missing {
		return herdr.Terminal{}, errors.New("gone")
	}
	return herdr.Terminal{Address: address, State: "live", Name: "Agent " + address,
		Labels: map[string]string{}, Status: &herdr.Status{App: "codex", State: "idle", Msg: "waiting"}}, nil
}

func TestUnitNativeHelpGroupsModes(t *testing.T) {
	entries := helpItems([]aerospace.Binding{
		{Mode: "main", Shortcut: "alt-h", Command: "focus left"},
		{Mode: "main", Shortcut: "alt-shift-h", Command: "move   left"},
		{Mode: "service", Shortcut: "r", Command: "flatten-workspace-tree"},
	}, nil)
	require.Equal(t, []nativemenu.Item{
		{Title: "Mode: main", Header: true},
		{Title: "alt-h        focus left", Monospace: true},
		{Title: "alt-shift-h  move left", Monospace: true},
		{Separator: true},
		{Title: "Mode: service", Header: true},
		{Title: "r            flatten-workspace-tree", Monospace: true},
	}, entries)
	require.Equal(t, "No AeroSpace bindings configured", helpItems(nil, nil)[1].Title)
	require.Equal(t, "Could not load bindings", helpItems(nil, errors.New("down"))[1].Title)
}

func TestUnitNativeDetailRows(t *testing.T) {
	rows := nativeDetailRows([][2]string{{"Agent", "codex"}, {"Message", ""}, {"Workspace/tab", strings.Repeat("x", 150)}})
	require.Len(t, rows, 2, "empty values are skipped")
	require.Equal(t, "Agent          codex", rows[0].Title)
	require.True(t, rows[0].Monospace)
	require.Empty(t, rows[0].Command)
	require.Len(t, []rune(strings.TrimPrefix(rows[1].Title, "Workspace/tab  ")), nativeValueLimit)
	require.True(t, strings.HasSuffix(rows[1].Title, "…"))
}

func TestUnitNativeHerdrGroupSubmenus(t *testing.T) {
	core := &nativeCore{agents: []herdr.Agent{
		{Address: "a", App: "codex", Status: "idle", Where: "ws:1", Cwd: "/tmp/a"},
		{Address: "b", App: "claude", Status: "working"},
		{Address: "c", App: "codex", Status: "idle", Cwd: "/tmp/c"},
	}, missing: "c"}
	item := NewHerdrItem(core, nil, 2)
	request, err := parseHerdrPopup(herdrToggleGroup, "idle")
	require.NoError(t, err)
	entries := item.nativeAgentList(t.Context(), request)
	require.Equal(t, nativemenu.Item{Title: "Ready agents", Header: true}, entries[0])
	require.Len(t, entries, 3, "only idle agents are listed")
	require.Equal(t, "a · codex · Ready · ws:1", entries[1].Title)
	require.Contains(t, entries[1].Items[0].Title, "Agent")
	found := false
	for _, row := range entries[1].Items {
		found = found || strings.Contains(row.Title, "waiting")
	}
	require.True(t, found, "a live lookup adds the agent's message")
	for _, row := range entries[2].Items {
		require.NotContains(t, row.Title, "waiting", "a failed lookup keeps the listed details")
	}
	require.Contains(t, entries[2].Items[len(entries[2].Items)-1].Title, "Ready (idle)")
	require.Equal(t, int64(2), core.gets.Load())

	core.listErr = errors.New("core down")
	failed := item.nativeAgentList(t.Context(), request)
	require.Equal(t, nativemenu.Item{Title: "Core unavailable", Disabled: true}, failed[1])
}

func TestUnitNativeHerdrDetailsRequest(t *testing.T) {
	core := &nativeCore{agents: []herdr.Agent{{Address: "a", App: "codex", Status: "idle"}}}
	host := herdrName("a")
	bar := &pointerTestBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{host: {}}},
		bounds: map[string][]popupwatch.Rect{host: {{X: 900, Y: 0, Width: 30, Height: 32}}}}
	received := fakeMenuHelper(t, PopupScope(bar))
	item := NewHerdrItem(core, bar, 2)
	require.NoError(t, item.NativePopup(t.Context(), herdrToggle, "a"))
	sent := <-received
	require.Equal(t, host, sent.Host)
	require.InDelta(t, 900, sent.Anchor.X, 0)
	require.Equal(t, nativemenu.Item{Title: "Agent a", Header: true}, sent.Items[0])
	require.True(t, IsHerdrToggle(herdrToggleList))
	require.False(t, IsHerdrToggle("list"))

	core.missing = "a"
	require.Equal(t, "Agent unavailable", item.nativeDetails(t.Context(), "a")[1].Title)
}
