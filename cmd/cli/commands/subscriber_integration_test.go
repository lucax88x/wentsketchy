//go:build darwin

//nolint:testpackage // Exercise the subscriber lifecycle with an isolated AeroSpace executable.
package commands

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/stretchr/testify/require"
)

func TestIntegrationSubscriberReconnectAndReload(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "subscribers")
	script := `#!/bin/sh
echo $$ >> "$SUBSCRIBER_TEST_PIDS"
printf '%s\n' '{"_event":"focus-changed","windowId":42}'
printf '%s\n' '{"_event":"focused-workspace-changed","workspace":"2","prevWorkspace":"1"}'
printf '%s\n' '{"_event":"window-detected","windowId":43}'
exec /bin/sleep 60
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	t.Setenv("SUBSCRIBER_TEST_PIDS", pidFile)
	di := &wentsketchy.Wentsketchy{Logger: testutils.CreateTestLogger()}
	start := func() (context.CancelFunc, <-chan struct{}, <-chan barEvent) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		stream := make(chan barEvent, 16)
		go func() { defer close(done); subscribe(ctx, di, stream) }()
		t.Cleanup(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Error("subscriber did not shut down")
			}
		})
		return cancel, done, stream
	}
	readPIDs := func() []int {
		data, _ := os.ReadFile(pidFile)
		var pids []int
		for _, field := range strings.Fields(string(data)) {
			pid, err := strconv.Atoi(field)
			require.NoError(t, err)
			pids = append(pids, pid)
		}
		return pids
	}
	cancel, done, stream := start()
	var pids []int
	require.Eventually(t, func() bool { pids = readPIDs(); return len(pids) == 1 }, 3*time.Second, 10*time.Millisecond)
	seen := map[string]bool{}
	require.Eventually(t, func() bool {
		select {
		case event := <-stream:
			seen[event.Kind] = true
			if event.Kind == "focus-changed" {
				require.Equal(t, 42, event.Window)
			}
			if event.Kind == "focused-workspace-changed" {
				require.Equal(t, "2", event.Workspace)
				require.Equal(t, "1", event.Prev)
			}
		default:
		}
		return seen["focus-changed"] && seen["focused-workspace-changed"] && seen["window-detected"]
	}, 3*time.Second, 10*time.Millisecond)
	// An AeroSpace restart closes the old stream; exactly one replacement must remain.
	require.NoError(t, syscall.Kill(pids[0], syscall.SIGTERM))
	require.Eventually(t, func() bool { pids = readPIDs(); return len(pids) == 2 }, 3*time.Second, 10*time.Millisecond)
	require.ErrorIs(t, syscall.Kill(pids[0], 0), syscall.ESRCH)
	require.NoError(t, syscall.Kill(pids[1], 0))
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("subscriber did not stop")
	}
	require.ErrorIs(t, syscall.Kill(pids[1], 0), syscall.ESRCH)
	// A new start after a reload must not retain an earlier subscription.
	cancel, done, _ = start()
	require.Eventually(t, func() bool { pids = readPIDs(); return len(pids) == 3 }, 3*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("reloaded subscriber did not stop")
	}
	require.Len(t, readPIDs(), 3)
	for _, pid := range pids {
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
	}
}
