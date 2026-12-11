//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestIntegrationWiFiCallbacks(t *testing.T) {
	testutils.RequireNativeSession(t)
	if os.Getenv("WENTSKETCHY_TEST_CLI") == "" {
		t.Skip("requires WENTSKETCHY_TEST_CLI pointing to the built test CLI")
	}
	ctx, native := isolatedHerdrBar(t)
	bar, dir := isolatedPopupCallbacks(t, native)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("right: [wifi]\n"), 0600))
	logger := testutils.CreateTestLogger()
	item := items.NewWiFiItem(logger, command.NewCommand(logger))
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	batches, err = item.Init(ctx, "right", batches)
	require.NoError(t, err)
	batches = append(batches, []string{"--set", "wifi", "updates=off", "script="})
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	// Real macOS collection must distinguish a redacted SSID from a disconnection.
	batches, err = item.Update(ctx, nil, "right", &args.In{Name: "wifi", Event: "wifi_change"})
	require.NoError(t, err)
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	require.NotEqual(t, "N/A", readPopupRow(ctx, t, native, "wifi").Label.Value)
	click := func(name, button string) {
		t.Helper()
		out, err := bar.output(ctx, "--query", name)
		require.NoError(t, err)
		var state nativeProcessPopupItem
		require.NoError(t, json.Unmarshal(out, &state))
		cmd, err := bar.Callback(ctx, state.Scripting.ClickScript, "BUTTON="+button)
		require.NoError(t, err)
		out, err = cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	for _, position := range []string{"top", "bottom"} {
		require.NoError(t, bar.Run(ctx, []string{"--bar", "drawing=on", "position=" + position}))
		click("wifi", "right")
		require.Equal(t, "Status", readPopupRow(ctx, t, native, "wifi.row.0").Icon.Value)
		require.NotEqual(t, "N/A", readPopupRow(ctx, t, native, "wifi.row.0").Label.Value)
		requirePopupMenuGeometry(ctx, t, native, "wifi")
		before, err := bar.QueryBar(ctx)
		require.NoError(t, err)
		click("wifi.refresh", "left")
		after, err := bar.QueryBar(ctx)
		require.NoError(t, err)
		require.Equal(t, before.Items, after.Items, "fresh callback processes must reuse rows")
		click("wifi.close", "left")
		visible, err := bar.PopupVisible(ctx, "wifi")
		require.NoError(t, err)
		require.False(t, visible)
		click("wifi.detail", "right")
		// Server-triggered callbacks need the isolated environment embedded too.
		require.NoError(t, item.Details(ctx, bar, "page"))
		require.NoError(t, bar.Run(ctx, []string{"--trigger", "mouse.exited.global"}))
		require.Eventually(t, func() bool {
			open, queryErr := bar.PopupVisible(ctx, "wifi")
			return queryErr == nil && !open
		}, 3*time.Second, 20*time.Millisecond)
	}
	// Opening the real native chooser is opt-in; it never selects a network.
	if os.Getenv("WENTSKETCHY_NATIVE_WIFI_MENU") == "1" {
		click("wifi", "right")
		click("wifi", "left")
		visible, err := bar.PopupVisible(ctx, "wifi")
		require.NoError(t, err)
		require.False(t, visible, "native chooser must close the custom details popup first")
	}
}

func TestIntegrationWiFiCollectionDeadline(t *testing.T) {
	testutils.RequireNativeSession(t)
	logger := testutils.CreateTestLogger()
	item := items.NewWiFiItem(logger, command.NewCommand(logger))
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	batches, err := item.Update(ctx, nil, "right", &args.In{Name: "wifi", Event: "routine"})
	require.NoError(t, err)
	require.NotContains(t, items.Flatten(batches...), "label=N/A")
}
