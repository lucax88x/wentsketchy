//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

type nativeProcessPopupItem struct {
	Geometry struct {
		Drawing string `json:"drawing"`
	} `json:"geometry"`
	Label struct {
		Value string `json:"value"`
	} `json:"label"`
	Icon struct {
		Value string `json:"value"`
	} `json:"icon"`
	Scripting struct {
		ClickScript string `json:"click_script"`
	} `json:"scripting"`
}

func TestIntegrationCPUProcessPopupIsolatedSketchybar(t *testing.T) {
	testutils.RequireNativeSession(t)
	if os.Getenv("WENTSKETCHY_TEST_CLI") == "" {
		t.Skip("requires WENTSKETCHY_TEST_CLI pointing to the built test CLI")
	}
	ctx, native := isolatedHerdrBar(t)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	bar, dir := isolatedPopupCallbacks(t, native)
	item := items.NewCPUItem(testutils.CreateTestLogger(), command.NewCommand(testutils.CreateTestLogger()))
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	batches, err = item.Init(ctx, "right", batches)
	require.NoError(t, err)
	// Prevent this test binary from being invoked by the bar's routine timer.
	batches = append(batches, []string{"--set", "cpu.percent", "updates=off", "script="})
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	require.NoError(t, item.Processes(ctx, bar, "toggle", 0))
	visible, err := bar.PopupVisible(ctx, "cpu.percent")
	require.NoError(t, err)
	require.True(t, visible)
	state := func(name string) nativeProcessPopupItem {
		t.Helper()
		out, err := bar.output(ctx, "--query", name)
		require.NoError(t, err)
		var result nativeProcessPopupItem
		require.NoError(t, json.Unmarshal(out, &result))
		return result
	}
	title := state("cpu.percent.title").Label.Value
	require.Contains(t, title, "Processes")
	require.Contains(t, title, "1/")
	first := state("cpu.percent.row.0")
	require.Equal(t, "on", first.Geometry.Drawing)
	require.NotEmpty(t, first.Label.Value)
	require.Contains(t, state("cpu.percent.header").Icon.Value, "PID")
	require.NoError(t, item.Processes(ctx, bar, "page", 999999))
	require.Equal(t, "off", state("cpu.percent.next").Geometry.Drawing)
	require.NoError(t, item.Processes(ctx, bar, "close", 0))
	// Exercise real CLI callbacks in separate processes against this isolated server.
	if cli := os.Getenv("WENTSKETCHY_TEST_CLI"); cli != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("right: [cpu]\n"), 0600))
		callback := func(argv ...string) {
			t.Helper()
			parts := []string{bar.CallbackScript(cli), "'cpu-processes'"}
			for _, arg := range argv {
				parts = append(parts, shellQuote(arg))
			}
			cmd, err := bar.Callback(ctx, strings.Join(parts, " "))
			require.NoError(t, err)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, string(output))
		}
		callback("toggle")
		visible, err = bar.PopupVisible(ctx, "cpu.percent")
		require.NoError(t, err)
		require.True(t, visible)
		refresh := state("cpu.percent.refresh").Scripting.ClickScript
		require.True(t, strings.Contains(refresh, "cpu-processes") && strings.Contains(refresh, "page"))
		callback("page", "1")
		require.Contains(t, state("cpu.percent.title").Label.Value, "2/")
		refresh = state("cpu.percent.refresh").Scripting.ClickScript
		refreshCmd, err := bar.Callback(ctx, refresh)
		require.NoError(t, err)
		refreshed, refreshErr := refreshCmd.CombinedOutput()
		require.NoError(t, refreshErr, string(refreshed))
		require.Contains(t, state("cpu.percent.title").Label.Value, "2/")
		callback("toggle")
		visible, err = bar.PopupVisible(ctx, "cpu.percent")
		require.NoError(t, err)
		require.False(t, visible)
	}
}
