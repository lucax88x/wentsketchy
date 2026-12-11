//go:build darwin && nativeintegration

package items_test

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

// A distinct instance still shares the desktop: native tests require a dedicated session.
type namedHerdrBar struct{ *testutils.NativeFixture }

func (bar namedHerdrBar) ItemBounds(ctx context.Context, name string) ([]popupwatch.Rect, error) {
	out, err := bar.output(ctx, "--query", name)
	if err != nil {
		return nil, err
	}
	return sketchybar.DecodeItemBounds(out)
}

func (bar namedHerdrBar) PopupToken(ctx context.Context, name string) (string, error) {
	out, err := bar.output(ctx, "--query", name+".body")
	if err != nil {
		return "", err
	}
	var item struct {
		Scripting struct {
			Script string `json:"script"`
		} `json:"scripting"`
	}
	if err := json.Unmarshal(out, &item); err != nil {
		return "", err
	}
	return strings.TrimPrefix(item.Scripting.Script, ": "), nil
}

func (bar namedHerdrBar) output(ctx context.Context, argv ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for {
		command, err := bar.Command(ctx, argv...)
		if err != nil {
			return nil, err
		}
		out, err := command.CombinedOutput()
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(out)) > 0 || len(argv) == 0 || argv[0] != "--query" {
			return out, nil
		}
		// Native queries can return empty while the server processes item batches.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (bar namedHerdrBar) Run(ctx context.Context, argv []string) error {
	_, err := bar.output(ctx, argv...)
	return err
}

func (bar namedHerdrBar) QueryBar(ctx context.Context) (query.Bar, error) {
	out, err := bar.output(ctx, "--query", "bar")
	if err != nil {
		return query.Bar{}, err
	}
	var result query.Bar
	err = json.Unmarshal(out, &result)
	return result, err
}

func (bar namedHerdrBar) PopupVisible(ctx context.Context, name string) (bool, error) {
	out, err := bar.output(ctx, "--query", name)
	if err != nil {
		return false, err
	}
	var result struct {
		Popup struct {
			Drawing string `json:"drawing"`
		} `json:"popup"`
	}
	err = json.Unmarshal(out, &result)
	return result.Popup.Drawing == "on", err
}

func isolatedHerdrBar(t *testing.T) (context.Context, namedHerdrBar) {
	t.Helper()
	fixture := testutils.NewNativeFixture(t, "#!/bin/sh\nexit 0\n")
	ctx, cancel := context.WithCancel(t.Context())
	cmd, err := fixture.Command(ctx, "--config", fixture.Config)
	require.NoError(t, err)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		cancel()
		err := cmd.Wait()
		if t.Failed() {
			t.Logf("SketchyBar exit: %v; output: %s", err, log.String())
		}
	})
	bar := namedHerdrBar{NativeFixture: fixture}
	require.Eventually(t, func() bool { _, err := bar.QueryBar(ctx); return err == nil }, 3*time.Second, 20*time.Millisecond)
	require.NoError(t, bar.Run(ctx, []string{"--bar", "drawing=off"}))
	return ctx, bar
}

func waitHerdrReady(ctx context.Context, t *testing.T, bar namedHerdrBar) {
	t.Helper()
	// Item initialization can briefly leave the server unable to answer queries.
	require.Eventually(t, func() bool {
		state, err := bar.QueryBar(ctx)
		return err == nil && slices.Contains(state.Items, "herdr.overflow")
	}, 3*time.Second, 25*time.Millisecond)
}

func TestIntegrationHerdrIsolatedSketchybar(t *testing.T) {
	testutils.RequireNativeSession(t)
	ctx, bar := isolatedHerdrBar(t)
	core := herdr.New("")
	watchCtx, stopWatch := context.WithCancel(ctx)
	changes := make(chan herdr.Change, 1)
	watchDone := make(chan struct{})
	go func() { defer close(watchDone); core.Watch(watchCtx, changes) }()
	t.Cleanup(func() { stopWatch(); <-watchDone })
	select {
	case change := <-changes:
		require.NoError(t, change.Err)
		require.True(t, change.Snapshot)
	case <-time.After(6 * time.Second):
		t.Fatal("Core did not supply an initial snapshot")
	}
	stopWatch()
	<-watchDone
	agents, err := core.List(ctx)
	require.NoError(t, err)
	if len(agents) == 0 {
		t.Skip("Core has no status-reporting agents")
	}
	item := items.NewHerdrItem(core, bar, 2)
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	batches, err = item.Init(ctx, sketchybar.PositionLeft, batches)
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	waitHerdrReady(ctx, t, bar)
	require.NoError(t, item.Render(ctx, agents, true))
	for _, status := range []string{"idle", "done", "error"} {
		count := 0
		for _, agent := range agents {
			if agent.Status == status {
				count++
			}
		}
		if count == 0 {
			continue
		}
		out, err := bar.output(ctx, "--query", "herdr.group."+status)
		require.NoError(t, err)
		var group struct {
			Label struct {
				Value string `json:"value"`
			} `json:"label"`
		}
		require.NoError(t, json.Unmarshal(out, &group))
		require.Equal(t, strconv.Itoa(count), group.Label.Value)
		require.NoError(t, item.Popup(ctx, "toggle-group", status))
		visible, err := bar.PopupVisible(ctx, "herdr.group."+status)
		require.NoError(t, err)
		require.True(t, visible)
		require.NoError(t, item.Popup(ctx, "close", "group:"+status))
	}
	agents = slices.DeleteFunc(agents, func(agent herdr.Agent) bool {
		return agent.Status == "idle" || agent.Status == "done" || agent.Status == "error"
	})
	if len(agents) == 0 {
		return
	}
	state, err := bar.QueryBar(ctx)
	require.NoError(t, err)
	firstIndex := slices.IndexFunc(agents, func(agent herdr.Agent) bool {
		return slices.Contains(state.Items, agentItemName(agent.Address))
	})
	require.NotEqual(t, -1, firstIndex)
	address := agents[firstIndex].Address
	first := agentItemName(address)
	out, err := bar.output(ctx, "--query", first)
	require.NoError(t, err)
	var rendered struct {
		Label struct {
			Value   string `json:"value"`
			Drawing string `json:"drawing"`
		} `json:"label"`
	}
	require.NoError(t, json.Unmarshal(out, &rendered))
	require.Empty(t, rendered.Label.Value)
	require.Equal(t, "off", rendered.Label.Drawing)
	require.NoError(t, item.Popup(ctx, "toggle", address))
	visible, err := bar.PopupVisible(ctx, first)
	require.NoError(t, err)
	require.True(t, visible)
	require.NoError(t, item.Popup(ctx, "close", address))
	if len(agents) > 2 {
		require.NoError(t, item.Popup(ctx, "toggle-list", "0"))
		visible, err = bar.PopupVisible(ctx, "herdr.overflow")
		require.NoError(t, err)
		require.True(t, visible)
	}
	require.NoError(t, item.Render(ctx, nil, true))
	state, err = bar.QueryBar(ctx)
	require.NoError(t, err)
	require.NotContains(t, state.Items, first)
}
