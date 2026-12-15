//nolint:testpackage // Verify startup ownership and fatal loop exits without touching live sessions.
package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/stretchr/testify/require"
)

func isolatedStartCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
}

func TestUnitDuplicateStartAbortsBeforeInitialization(t *testing.T) {
	isolatedStartCache(t)
	lock, err := acquireStartLock()
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Close() })
	wantOwner := strconv.Itoa(os.Getpid()) + "\n"
	data, err := os.ReadFile(lock.Name())
	require.NoError(t, err)
	require.Equal(t, wantOwner, string(data))

	di, core := loopDependencies([]string{"herdr"})
	// This dependency is intentionally absent: duplicate startup must not use it.
	di.Sketchybar = nil
	err = runStartCmd()(t.Context(), nil, nil, di)
	require.ErrorContains(t, err, fmt.Sprintf("another wentsketchy start is running (PID %d); startup aborted", os.Getpid()))
	require.Zero(t, core.watches.Load())
	data, err = os.ReadFile(lock.Name())
	require.NoError(t, err)
	require.Equal(t, wantOwner, string(data))

	// An older binary may hold the lock without having written its PID.
	require.NoError(t, lock.Truncate(0))
	duplicate, err := acquireStartLock()
	require.Nil(t, duplicate)
	require.ErrorContains(t, err, "lock "+lock.Name())
	require.ErrorContains(t, err, "startup aborted")
	require.FileExists(t, lock.Name())
	require.NoError(t, lock.Close())

	replacement, err := acquireStartLock()
	require.NoError(t, err)
	require.NoError(t, replacement.Close())
}

type querySessionBar struct {
	loopBar
	query func(context.Context) (query.Bar, error)
}

func (bar *querySessionBar) QueryBar(ctx context.Context) (query.Bar, error) {
	return bar.query(ctx)
}

func TestUnitSessionCheckRetriesWithoutWriting(t *testing.T) {
	bar := &querySessionBar{}
	session := newBarSession(bar)
	attempts := 0
	bar.query = func(context.Context) (query.Bar, error) {
		attempts++
		if attempts < 3 {
			return query.Bar{}, errors.New("temporary empty response")
		}
		return query.Bar{Items: []string{session.marker}}, nil
	}
	require.NoError(t, session.check(t.Context()))
	require.Equal(t, 3, attempts)

	bar.query = func(ctx context.Context) (query.Bar, error) {
		<-ctx.Done()
		return query.Bar{}, ctx.Err()
	}
	started := time.Now()
	err := session.check(t.Context())
	require.ErrorContains(t, err, "cannot verify SketchyBar session")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(started), 4*time.Second)
}

func TestUnitSessionCheckSurvivesFirstPopupRedraw(t *testing.T) {
	bar := &querySessionBar{}
	session := newBarSession(bar)
	bar.query = func(ctx context.Context) (query.Bar, error) {
		select {
		case <-ctx.Done():
			return query.Bar{}, ctx.Err()
		case <-time.After(1500 * time.Millisecond):
			return query.Bar{Items: []string{session.marker}}, nil
		}
	}
	require.NoError(t, session.check(t.Context()))
}

func TestUnitSessionLossPreventsSubscriberUpdates(t *testing.T) {
	for _, operation := range []string{"snapshot", "disconnected", "herdr flush", "aerospace flush", "focus"} {
		t.Run(operation, func(t *testing.T) {
			di, _ := loopDependencies([]string{"herdr", "aerospace"})
			bar := &querySessionBar{query: func(context.Context) (query.Bar, error) { return query.Bar{}, nil }}
			loop := &barLoop{di: di, session: newBarSession(bar)}
			var err error
			switch operation {
			case "snapshot":
				err = loop.herdrChange(t.Context(), herdr.Change{Snapshot: true})
			case "disconnected":
				err = loop.herdrChange(t.Context(), herdr.Change{Err: errors.New("Core disconnected")})
			case "herdr flush":
				loop.herdrDirty = true
				err = loop.flush(t.Context())
			case "aerospace flush":
				loop.aerospaceDirty = true
				err = loop.flush(t.Context())
			case "focus":
				err = loop.refreshAerospace(t.Context(), barEvent{Kind: "focus-changed"})
			}
			require.EqualError(t, err, sessionEndedMessage)
			// Session loss must not schedule a render retry.
			require.False(t, loop.herdrDirty)
			require.Zero(t, loop.herdrRetryAfter)
		})
	}
}

func TestUnitSessionVerifiedBeforeSubscribersStart(t *testing.T) {
	di, core := loopDependencies([]string{"herdr"})
	bar := &querySessionBar{query: func(context.Context) (query.Bar, error) { return query.Bar{}, nil }}
	require.EqualError(t, runSubscribers(t.Context(), di, newBarSession(bar)), sessionEndedMessage)
	require.Zero(t, core.watches.Load())
}

func TestUnitSubscribersWaitForSlowInitialBar(t *testing.T) {
	di, core := loopDependencies([]string{"herdr"})
	bar := &querySessionBar{}
	session := newBarSession(bar)
	ready := make(chan struct{})
	// Full native configurations can take longer than the former five-second
	// startup deadline. No subscriber may start until the marker is queryable.
	timer := time.AfterFunc(6*time.Second, func() { close(ready) })
	defer timer.Stop()
	bar.query = func(ctx context.Context) (query.Bar, error) {
		select {
		case <-ctx.Done():
			return query.Bar{}, ctx.Err()
		case <-ready:
			return query.Bar{Items: []string{session.marker}}, nil
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var runErr error
	go func() {
		runErr = runSubscribers(ctx, di, session)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("subscriber cleanup timed out")
		}
	})
	require.Zero(t, core.watches.Load())
	require.Eventually(t, func() bool { return core.watches.Load() == 1 }, 8*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case <-done:
		require.NoError(t, runErr)
	case <-time.After(3 * time.Second):
		t.Fatal("subscriber shutdown timed out")
	}
	require.EqualValues(t, 1, core.stops.Load())
}

func TestUnitIdleSessionLossStopsSubscribersAndReleasesLock(t *testing.T) {
	isolatedStartCache(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "subscriber")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(`#!/bin/sh
echo $$ > "$SESSION_UNIT_PID"
exec /bin/sleep 60
`), 0700))
	t.Setenv("PATH", dir)
	t.Setenv("SESSION_UNIT_PID", pidFile)
	di, core := loopDependencies([]string{"herdr", "aerospace"})
	bar := &querySessionBar{}
	session := newBarSession(bar)
	var lost atomic.Bool
	var checks atomic.Int32
	bar.query = func(context.Context) (query.Bar, error) {
		checks.Add(1)
		if lost.Load() {
			return query.Bar{}, nil
		}
		return query.Bar{Items: []string{session.marker}}, nil
	}
	lock, err := acquireStartLock()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		err := runSubscribers(ctx, di, session)
		_ = lock.Close()
		done <- err
	}()
	require.Eventually(t, func() bool { return core.watches.Load() == 1 }, time.Second, time.Millisecond)
	var pid int
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return pid > 0
	}, 5*time.Second, 10*time.Millisecond)
	// Let both initial subscriber events finish, then lose the session while idle.
	require.Eventually(t, func() bool { return checks.Load() >= 3 }, time.Second, time.Millisecond)
	lost.Store(true)
	select {
	case err := <-done:
		require.EqualError(t, err, sessionEndedMessage)
	case <-time.After(3 * time.Second):
		t.Fatal("idle loop did not stop after session loss")
	}
	require.EqualValues(t, 1, core.stops.Load())
	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
	require.Zero(t, core.lists.Load())
	replacement, err := acquireStartLock()
	require.NoError(t, err)
	require.Equal(t, filepath.Base(lock.Name()), filepath.Base(replacement.Name()))
	require.NoError(t, replacement.Close())
}

func TestUnitStopStartOwner(t *testing.T) {
	isolatedStartCache(t)
	// No running start: nothing to stop, and the lock stays available.
	require.NoError(t, stopStartOwner(t.Context()))
	lock, err := acquireStartLock()
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Close() })
	// The owner here is this test process, which must never be signalled.
	require.ErrorContains(t, stopStartOwner(t.Context()), "no valid owner")
	require.NoError(t, lock.Close())
	require.NoError(t, stopStartOwner(t.Context()))
}
