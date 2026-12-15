//nolint:testpackage // Reproduce verification outages with fake time and services.
package commands

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/stretchr/testify/require"
)

func TestUnitLateVerificationResponseIsRecoverable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bar := &querySessionBar{}
		session := newBarSession(bar)
		bar.query = func(ctx context.Context) (query.Bar, error) {
			<-ctx.Done()
			return query.Bar{Items: []string{session.marker}}, nil
		}
		err := session.check(t.Context())
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.True(t, verificationUnavailable(err))
	})
}

func TestUnitSessionRecoveryResumesAndReconciles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		di, _ := loopDependencies([]string{"aerospace", "herdr"})
		var logs bytes.Buffer
		di.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
		bar := &querySessionBar{}
		session := newBarSession(bar)
		started := time.Now()
		bar.query = func(context.Context) (query.Bar, error) {
			if time.Since(started) < 5*time.Second {
				return query.Bar{}, errors.New("temporary empty response")
			}
			return query.Bar{Items: []string{session.marker}}, nil
		}
		loop := &barLoop{di: di, session: session, herdrRetryAfter: started.Add(time.Hour)}
		err := session.check(t.Context())
		require.True(t, verificationUnavailable(err))
		require.NoError(t, loop.recoverSession(t.Context(), err))
		require.GreaterOrEqual(t, time.Since(started), 5*time.Second)
		require.True(t, loop.aerospaceDirty)
		require.True(t, loop.herdrDirty)
		require.Zero(t, loop.herdrRetryAfter)
		require.Equal(t, 1, strings.Count(logs.String(), "pausing updates"))
		require.Equal(t, 1, strings.Count(logs.String(), "resuming updates"))
	})
}

func TestUnitSessionRecoveryStopsOnReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		di, _ := loopDependencies([]string{"herdr"})
		bar := &querySessionBar{query: func(context.Context) (query.Bar, error) { return query.Bar{}, nil }}
		loop := &barLoop{di: di, session: newBarSession(bar)}
		failure := &sessionError{reason: "session_verification_timeout", err: context.DeadlineExceeded}
		err := loop.recoverSession(t.Context(), failure)
		require.EqualError(t, err, sessionEndedMessage)
		require.False(t, loop.herdrDirty)
	})
}

func TestUnitSessionRecoveryRetriesAfterQuietMinute(t *testing.T) {
	for _, sameSession := range []bool{true, false} {
		t.Run(strconv.FormatBool(sameSession), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				di, _ := loopDependencies([]string{"herdr"})
				bar := &querySessionBar{}
				session := newBarSession(bar)
				started := time.Now()
				bar.query = func(context.Context) (query.Bar, error) {
					elapsed := time.Since(started)
					if elapsed < 30*time.Second {
						return query.Bar{}, errors.New("empty response")
					}
					require.Equal(t, 90*time.Second, elapsed, "first query after the pause")
					if sameSession {
						return query.Bar{Items: []string{session.marker}}, nil
					}
					return query.Bar{}, nil
				}
				loop := &barLoop{di: di, session: session}
				err := loop.recoverSession(t.Context(), &sessionError{reason: sessionVerificationTimeoutReason})
				if sameSession {
					require.NoError(t, err)
				} else {
					require.EqualError(t, err, sessionEndedMessage)
				}
				require.Equal(t, sameSession, loop.herdrDirty)
			})
		})
	}
}

func TestUnitSessionRecoveryIsBoundedAndCancellable(t *testing.T) {
	for _, cancelAfter := range []time.Duration{0, 2 * time.Second, time.Minute, 95 * time.Second} {
		t.Run(cancelAfter.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				di, _ := loopDependencies([]string{"herdr"})
				bar := &querySessionBar{query: func(ctx context.Context) (query.Bar, error) {
					<-ctx.Done()
					return query.Bar{}, ctx.Err()
				}}
				loop := &barLoop{di: di, session: newBarSession(bar)}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if cancelAfter > 0 {
					time.AfterFunc(cancelAfter, cancel)
				}
				started := time.Now()
				failure := &sessionError{reason: "session_verification_timeout", err: context.DeadlineExceeded}
				err := loop.recoverSession(ctx, failure)
				if cancelAfter > 0 {
					require.ErrorIs(t, err, context.Canceled)
					require.Equal(t, cancelAfter, time.Since(started))
				} else {
					require.True(t, verificationUnavailable(err))
					require.ErrorIs(t, err, context.DeadlineExceeded)
					require.Equal(t, 2*time.Minute, time.Since(started))
				}
			})
		})
	}
}

type recoveryBar struct {
	querySessionBar
	unavailable  atomic.Bool
	writes       atomic.Int32
	writesPaused atomic.Int32
}

func (bar *recoveryBar) Run(context.Context, []string) error {
	if bar.unavailable.Load() {
		bar.writesPaused.Add(1)
	}
	bar.writes.Add(1)
	return nil
}

func TestIntegrationSessionRecoveryKeepsBothSubscribers(t *testing.T) {
	isolatedStartCache(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pids")
	script := "#!/bin/sh\necho $$ >> \"$RECOVERY_TEST_PIDS\"\nexec /bin/sleep 60\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	t.Setenv("RECOVERY_TEST_PIDS", pidFile)
	di, core := loopDependencies([]string{"aerospace", "herdr"})
	bar := &recoveryBar{}
	session := newBarSession(bar)
	failed := make(chan struct{})
	var firstFailure sync.Once
	var checks atomic.Int32
	bar.query = func(context.Context) (query.Bar, error) {
		checks.Add(1)
		if bar.unavailable.Load() {
			firstFailure.Do(func() { close(failed) })
			return query.Bar{}, errors.New("temporary empty response")
		}
		return query.Bar{Items: []string{session.marker, "herdr", "herdr.overflow"}}, nil
	}
	di.Sketchybar = bar
	di.Config = config.NewConfig(di.Config.Cfg, di.Logger, bar, di.Config.IndexedItems,
		items.WentsketchyItems{Herdr: items.NewHerdrItem(core, bar, 6)})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runSubscribers(ctx, di, session) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(3 * time.Second):
			t.Error("subscriber cleanup timed out")
		}
	})
	var pid int
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return pid > 0 && core.watches.Load() == 1 && checks.Load() >= 3 && bar.writes.Load() >= 1
	}, 5*time.Second, 10*time.Millisecond)
	bar.unavailable.Store(true)
	select {
	case <-failed:
	case <-time.After(2 * time.Second):
		t.Fatal("runtime verification did not run")
	}
	select {
	case err := <-done:
		close(done)
		t.Fatalf("subscribers stopped during transient failure: %v", err)
	case <-time.After(3500 * time.Millisecond):
	}
	require.NoError(t, syscall.Kill(pid, 0))
	require.Zero(t, core.stops.Load())
	bar.unavailable.Store(false)
	require.Eventually(t, func() bool { return core.lists.Load() > 0 }, 3*time.Second, 10*time.Millisecond)
	require.EqualValues(t, 1, core.watches.Load())
	require.Zero(t, core.stops.Load())
	require.Zero(t, bar.writesPaused.Load())
	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	require.Len(t, strings.Fields(string(data)), 1)
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
		close(done)
	case <-time.After(3 * time.Second):
		t.Fatal("recovered subscribers did not stop")
	}
	require.EqualValues(t, 1, core.stops.Load())
	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
}
