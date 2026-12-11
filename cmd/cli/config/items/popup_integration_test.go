//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

// The native server and all generations of callbacks share one fixture environment.
type popupCallbackBar struct {
	namedHerdrBar
	testExecutable, callback string
}

func (bar popupCallbackBar) Run(ctx context.Context, argv []string) error {
	argv = append([]string(nil), argv...)
	for index, arg := range argv {
		if strings.HasPrefix(arg, "script=") || strings.HasPrefix(arg, "click_script=") {
			argv[index] = strings.ReplaceAll(arg, shellQuote(bar.testExecutable), bar.callback)
		}
	}
	return bar.namedHerdrBar.Run(ctx, argv)
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }

func isolatedPopupCallbacks(t *testing.T, native namedHerdrBar) (popupCallbackBar, string) {
	t.Helper()
	dir := native.Dir
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("right: [cpu]\n"), 0600))
	testExecutable, err := os.Executable()
	require.NoError(t, err)
	return popupCallbackBar{namedHerdrBar: native, testExecutable: testExecutable,
		callback: native.CallbackScript(os.Getenv("WENTSKETCHY_TEST_CLI")),
	}, dir
}

func TestIntegrationPopupGlobalDismissal(t *testing.T) {
	testutils.RequireNativeSession(t)
	if os.Getenv("WENTSKETCHY_TEST_CLI") == "" {
		t.Skip("requires WENTSKETCHY_TEST_CLI pointing to the built test CLI")
	}
	ctx, native := isolatedHerdrBar(t)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	bar, dir := isolatedPopupCallbacks(t, native)
	// A dismissal callback must never collect process data.
	marker := filepath.Join(dir, "unexpected-collection")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ps"),
		[]byte("#!/bin/sh\necho collected > "+shellQuote(marker)+"\nexit 1\n"), 0700))
	item := items.NewCPUItem(testutils.CreateTestLogger(), command.NewCommand(testutils.CreateTestLogger()))
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	batches, err = item.Init(ctx, "right", batches)
	require.NoError(t, err)
	batches = append(batches, []string{"--set", "cpu.percent", "updates=off", "script="},
		[]string{"--add", "event", "popup_test_other"},
		[]string{"--subscribe", "cpu.percent.dismiss", "popup_test_other"})
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	listenerScript := func(enabled bool) string {
		t.Helper()
		out, err := bar.output(ctx, "--query", "cpu.percent.dismiss")
		require.NoError(t, err)
		var state struct {
			Geometry struct {
				Drawing string `json:"drawing"`
			} `json:"geometry"`
			Scripting struct {
				Script     string `json:"script"`
				Updates    string `json:"updates"`
				UpdateFreq int    `json:"update_freq"`
			} `json:"scripting"`
		}
		require.NoError(t, json.Unmarshal(out, &state))
		require.Equal(t, "off", state.Geometry.Drawing)
		require.Zero(t, state.Scripting.UpdateFreq)
		updates := "off"
		if enabled {
			updates = "on"
		}
		require.Equal(t, updates, state.Scripting.Updates)
		return state.Scripting.Script
	}
	require.Empty(t, listenerScript(false))
	for range 2 {
		require.NoError(t, item.Processes(ctx, bar, "toggle", 0))
		require.Contains(t, listenerScript(true), bar.callback)
		for _, argv := range [][]string{{"--update"}, {"--trigger", "popup_test_other"}} {
			require.NoError(t, bar.Run(ctx, argv))
			// Allow asynchronous scripts to finish before checking visibility.
			require.Never(t, func() bool {
				visible, err := bar.PopupVisible(ctx, "cpu.percent")
				return err != nil || !visible
			}, 150*time.Millisecond, 20*time.Millisecond)
		}
		require.NoError(t, item.Processes(ctx, bar, "page", 1))
		require.Contains(t, listenerScript(true), bar.callback)
		require.NoError(t, bar.Run(ctx, []string{"--trigger", "mouse.exited.global"}))
		require.Eventually(t, func() bool {
			visible, err := bar.PopupVisible(ctx, "cpu.percent")
			return err == nil && !visible
		}, 3*time.Second, 20*time.Millisecond)
		require.Empty(t, listenerScript(false))
		bodyVisible, err := bar.PopupVisible(ctx, "cpu.percent.body")
		require.NoError(t, err)
		require.False(t, bodyVisible, "dismissal must hide the content and footer together")
		require.NoFileExists(t, marker)
	}
}

type blockedPopupRunner struct {
	started chan struct{}
	release <-chan struct{}
}

func TestIntegrationPopupPointerFallback(t *testing.T) {
	testutils.RequireNativeSession(t)
	if os.Getenv("WENTSKETCHY_TEST_CLI") == "" {
		t.Skip("requires WENTSKETCHY_TEST_CLI pointing to the built test CLI")
	}
	ctx, native := isolatedHerdrBar(t)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	bar, _ := isolatedPopupCallbacks(t, native)
	watcher := items.NewPopupWatcher(bar)
	events, listenerDone := make(chan popupwatch.Entry, 8), make(chan error, 1)
	go func() { listenerDone <- watcher.Listen(ctx, events) }()
	defer func() { cancel(); require.NoError(t, <-listenerDone) }()
	require.Eventually(t, func() bool { return popupwatch.Available(bar.PopupWatchScope()) }, time.Second, time.Millisecond)
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	defer finish()
	item := items.NewCPUItem(testutils.CreateTestLogger(), blockedPopupRunner{started: started, release: release})
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	batches, err = item.Init(ctx, "right", batches)
	require.NoError(t, err)
	batches = append(batches, []string{"--set", "cpu.percent", "updates=off", "script="},
		[]string{"--bar", "drawing=on"})
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	result := make(chan error, 1)
	go func() { result <- item.Processes(ctx, bar, "toggle", 0) }()
	var entry popupwatch.Entry
	select {
	case entry = <-events:
	case <-ctx.Done():
		t.Fatal("popup did not notify the running pointer watcher")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("collection did not start")
	}
	pointer, available := popupwatch.Sample()
	if !available || slices.ContainsFunc(entry.Bounds, func(rect popupwatch.Rect) bool { return rect.Contains(pointer.Point) }) {
		t.Skip("native dismissal check needs the current pointer outside the isolated popup")
	}
	require.NotEmpty(t, entry.Bounds)
	watcher.Update(entry)
	require.NoError(t, watcher.Check(ctx, nil))
	visible, err := bar.PopupVisible(ctx, "cpu.percent")
	require.NoError(t, err)
	require.False(t, visible)
	pending, err := bar.PopupToken(ctx, "cpu.percent")
	require.NoError(t, err)
	require.Empty(t, pending)
	finish()
	require.NoError(t, <-result)
	visible, err = bar.PopupVisible(ctx, "cpu.percent")
	require.NoError(t, err)
	require.False(t, visible, "completed collection must not reopen the dismissed popup")
}

func (runner blockedPopupRunner) Run(ctx context.Context, _ string, _ ...string) (string, error) {
	close(runner.started)
	select {
	case <-runner.release:
		return "123 10 1 Finished process", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestIntegrationPopupLoadingCanBeDismissed(t *testing.T) {
	testutils.RequireNativeSession(t)
	if os.Getenv("WENTSKETCHY_TEST_CLI") == "" {
		t.Skip("requires WENTSKETCHY_TEST_CLI pointing to the built test CLI")
	}
	ctx, native := isolatedHerdrBar(t)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	bar, _ := isolatedPopupCallbacks(t, native)
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(release) }) }
	t.Cleanup(finish)
	item := items.NewCPUItem(testutils.CreateTestLogger(), blockedPopupRunner{started: started, release: release})
	batches, err := items.Defaults(nil)
	require.NoError(t, err)
	batches, err = item.Init(ctx, "right", batches)
	require.NoError(t, err)
	batches = append(batches, []string{"--set", "cpu.percent", "updates=off", "script="})
	require.NoError(t, bar.Run(ctx, items.Flatten(batches...)))
	result := make(chan error, 1)
	go func() { result <- item.Processes(ctx, bar, "toggle", 0) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("process collection did not start")
	}
	visible, err := bar.PopupVisible(ctx, "cpu.percent")
	require.NoError(t, err)
	require.True(t, visible, "popup must open before process discovery completes")
	require.Equal(t, "Loading…", readPopupRow(ctx, t, native, "cpu.percent.header").Label.Value)
	require.Contains(t, readPopupRow(ctx, t, native, "cpu.percent.row.0").Label.Value, "━")
	pending, err := bar.PopupToken(ctx, "cpu.percent")
	require.NoError(t, err)
	require.NotEmpty(t, pending)
	require.NoError(t, bar.Run(ctx, []string{"--update"}))
	current, err := bar.PopupToken(ctx, "cpu.percent")
	require.NoError(t, err)
	require.Equal(t, pending, current, "forced updates must not consume the pending load")
	// The real close callback runs in another process while discovery is blocked.
	require.NoError(t, bar.Run(ctx, []string{"--trigger", "mouse.exited.global"}))
	require.Eventually(t, func() bool {
		isVisible, queryErr := bar.PopupVisible(ctx, "cpu.percent")
		return queryErr == nil && !isVisible
	}, 2*time.Second, 20*time.Millisecond)
	finish()
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("loading callback did not finish")
	}
	visible, err = bar.PopupVisible(ctx, "cpu.percent")
	require.NoError(t, err)
	require.False(t, visible, "finishing discovery must not reopen the popup")
	token, err := bar.PopupToken(ctx, "cpu.percent")
	require.NoError(t, err)
	require.Empty(t, token)
}
