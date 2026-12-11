//go:build darwin && nativeintegration

package items_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/clock"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestIntegrationDateCalendarCallbacks(t *testing.T) {
	testutils.RequireNativeSession(t)
	if os.Getenv("WENTSKETCHY_TEST_CLI") == "" {
		t.Skip("requires WENTSKETCHY_TEST_CLI pointing to the built test CLI")
	}
	ctx, native := isolatedHerdrBar(t)
	bar, dir := isolatedPopupCallbacks(t, native)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("right: [date, calendar]\n"), 0600))
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	now := time.Now()
	date := items.NewDateItem(clock.NewSystemCock())
	batches, err = date.Init(ctx, "right", batches)
	require.NoError(t, err)
	// Keep all test-driven refreshes explicit.
	batches = append(batches, []string{"--set", "date", "updates=off", "script="})
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	label := readPopupRow(ctx, t, native, "date").Label.Value
	require.Contains(t, []string{now.Format("Mon 2 Jan · 15:04"), time.Now().Format("Mon 2 Jan · 15:04")}, label)
	click := func(name string) {
		t.Helper()
		out, err := bar.output(ctx, "--query", name)
		require.NoError(t, err)
		var state nativeProcessPopupItem
		require.NoError(t, json.Unmarshal(out, &state))
		cmd, err := bar.Callback(ctx, state.Scripting.ClickScript)
		require.NoError(t, err)
		out, err = cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	for _, position := range []string{"top", "bottom"} {
		require.NoError(t, bar.Run(ctx, []string{"--bar", "drawing=on", "position=" + position}))
		click("date")
		require.Equal(t, time.Now().Format("January 2006"), readPopupRow(ctx, t, native, "date.title").Label.Value)
		requirePopupMenuGeometry(ctx, t, native, "date")
		require.NoError(t, date.Popup(ctx, bar, "page", (2026-1)*12+12))
		click("date.next")
		require.Equal(t, "January 2027", readPopupRow(ctx, t, native, "date.title").Label.Value)
		click("date.previous")
		require.Equal(t, "December 2026", readPopupRow(ctx, t, native, "date.title").Label.Value)
		require.NoError(t, date.Popup(ctx, bar, "page", (2026-1)*12+3))
		require.Equal(t, "on", readPopupRow(ctx, t, native, "date.row.6").Geometry.Drawing)
		requirePopupMenuGeometry(ctx, t, native, "date")
		require.NoError(t, date.Popup(ctx, bar, "page", (2021-1)*12+2))
		require.Equal(t, "off", readPopupRow(ctx, t, native, "date.row.6").Geometry.Drawing)
		requirePopupMenuGeometry(ctx, t, native, "date")
		click("date.refresh")
		require.Equal(t, time.Now().Format("January 2006"), readPopupRow(ctx, t, native, "date.title").Label.Value)
		// Native events need the isolated callback environment too.
		require.NoError(t, date.Popup(ctx, bar, "page", 0))
		require.NoError(t, bar.Run(ctx, []string{"--trigger", "mouse.exited.global"}))
		require.Eventually(t, func() bool {
			visible, err := bar.PopupVisible(ctx, "date")
			return err == nil && !visible
		}, 3*time.Second, 20*time.Millisecond)
		click("date")
		click("date.close")
		visible, err := bar.PopupVisible(ctx, "date.body")
		require.NoError(t, err)
		require.False(t, visible)
	}
	inventory, err := bar.QueryBar(ctx)
	require.NoError(t, err)
	require.Contains(t, inventory.Items, "date")
	require.NotContains(t, inventory.Items, "calendar")
}
