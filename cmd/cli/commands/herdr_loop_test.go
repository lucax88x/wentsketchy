//nolint:testpackage // Verify the serial loop and subscriber ownership without changing live sessions.
package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/stretchr/testify/require"
)

type loopCore struct {
	herdr.API
	lists   atomic.Int32
	watches atomic.Int32
	stops   atomic.Int32
}

func (core *loopCore) List(context.Context) ([]herdr.Agent, error) {
	core.lists.Add(1)
	return nil, nil
}

func (core *loopCore) Watch(ctx context.Context, changes chan<- herdr.Change) {
	core.watches.Add(1)
	select {
	case changes <- herdr.Change{Snapshot: true}:
	case <-ctx.Done():
	}
	<-ctx.Done()
	core.stops.Add(1)
}

type loopBar struct{ sketchybar.API }

func (bar *loopBar) PopupWatchScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*loopBar) QueryBar(context.Context) (query.Bar, error) {
	return query.Bar{Items: []string{"herdr", "herdr.overflow"}}, nil
}

func (*loopBar) Run(context.Context, []string) error { return nil }

type loopItem struct{ items.WentsketchyItem }

func (loopItem) Update(_ context.Context, batches items.Batches, _ sketchybar.Position, _ *args.In) (items.Batches, error) {
	return batches, nil
}

func loopDependencies(names []string) (*wentsketchy.Wentsketchy, *loopCore) {
	core := &loopCore{}
	bar := &loopBar{}
	logger := testutils.CreateTestLogger()
	cfg := config.NewConfig(&config.Cfg{Left: names}, logger, bar,
		items.IndexedWentsketchyItems{"aerospace": loopItem{}, "herdr": loopItem{}},
		items.WentsketchyItems{Herdr: items.NewHerdrItem(core, bar, 6)})
	return &wentsketchy.Wentsketchy{Logger: logger, Herdr: core, Config: cfg, Sketchybar: bar}, core
}

func TestUnitHerdrLoopCoalescesAndRecovers(t *testing.T) {
	di, core := loopDependencies([]string{"herdr"})
	loop := &barLoop{di: di}
	require.NoError(t, loop.herdrChange(t.Context(), herdr.Change{Snapshot: true}))
	for range 100 {
		require.NoError(t, loop.herdrChange(t.Context(), herdr.Change{}))
	}
	require.Zero(t, core.lists.Load())
	require.NoError(t, loop.flush(t.Context()))
	require.EqualValues(t, 1, core.lists.Load())
	require.NoError(t, loop.flush(t.Context()))
	require.EqualValues(t, 1, core.lists.Load())
	require.NoError(t, loop.herdrChange(t.Context(), herdr.Change{Snapshot: true, Agents: []herdr.Agent{{Address: "t1", Status: "done"}}}))
	require.True(t, loop.herdrConnected)
	require.False(t, loop.herdrDirty)
}

type retryLoopBar struct {
	loopBar
	unavailable bool
}

func (bar *retryLoopBar) QueryBar(ctx context.Context) (query.Bar, error) {
	if bar.unavailable {
		return query.Bar{}, errors.New("temporary empty SketchyBar response")
	}
	return bar.loopBar.QueryBar(ctx)
}

func TestUnitHerdrLoopRetriesInitialRender(t *testing.T) {
	di, core := loopDependencies([]string{"herdr"})
	bar := &retryLoopBar{unavailable: true}
	di.Config.Items.Herdr = items.NewHerdrItem(core, bar, 6)
	loop := &barLoop{di: di}
	require.NoError(t, loop.herdrChange(t.Context(), herdr.Change{Snapshot: true}))
	require.True(t, loop.herdrConnected)
	require.True(t, loop.herdrDirty)
	// The retry waits before querying again, then reconciles without needing another Core event.
	require.NoError(t, loop.flush(t.Context()))
	require.Zero(t, core.lists.Load())
	bar.unavailable = false
	loop.herdrRetryAfter = time.Time{}
	require.NoError(t, loop.flush(t.Context()))
	require.EqualValues(t, 1, core.lists.Load())
	require.False(t, loop.herdrDirty)
}

func TestUnitSubscriberCombinations(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(`#!/bin/sh
echo $$ >> "$HERDR_LOOP_PIDS"
exec /bin/sleep 60
`), 0700))
	t.Setenv("PATH", dir)
	for _, names := range [][]string{{"herdr"}, {"aerospace"}, {"aerospace", "herdr"}, nil} {
		t.Run(strings.Join(names, "+"), func(t *testing.T) {
			pidsFile := filepath.Join(t.TempDir(), "pids")
			t.Setenv("HERDR_LOOP_PIDS", pidsFile)
			di, core := loopDependencies(names)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- runSubscribers(ctx, di, nil) }()
			t.Cleanup(func() {
				cancel()
				select {
				case err := <-done:
					require.NoError(t, err)
				case <-time.After(2 * time.Second):
					t.Error("subscriber cleanup timed out")
				}
			})
			if slices.Contains(names, "herdr") {
				require.Eventually(t, func() bool { return core.watches.Load() == 1 }, time.Second, time.Millisecond)
			}
			if slices.Contains(names, "aerospace") {
				// Wait for the fake shell process to start before measuring shutdown.
				require.Eventually(t, func() bool { data, _ := os.ReadFile(pidsFile); return len(strings.Fields(string(data))) == 1 },
					5*time.Second, 10*time.Millisecond)
			}
			cancel()
			select {
			case err := <-done:
				require.NoError(t, err)
				close(done)
			case <-time.After(2 * time.Second):
				t.Fatal("subscriber shutdown timed out")
			}
			wantHerdr := int32(0)
			if slices.Contains(names, "herdr") {
				wantHerdr = 1
			}
			require.Equal(t, wantHerdr, core.watches.Load())
			require.Equal(t, wantHerdr, core.stops.Load())
			data, _ := os.ReadFile(pidsFile)
			for _, raw := range strings.Fields(string(data)) {
				pid, err := strconv.Atoi(raw)
				require.NoError(t, err)
				require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
			}
		})
	}
}
