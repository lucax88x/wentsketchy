//nolint:testpackage // Drive the helper supervisor with stand-in helper scripts.
package commands

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitMenuHelperReceivesSocketAndCleansUp(t *testing.T) {
	scope := t.TempDir()
	dir := t.TempDir()
	record, release := filepath.Join(dir, "args"), filepath.Join(dir, "release")
	helper := filepath.Join(dir, "helper")
	// A stand-in helper: record its arguments, then wait while the test binds
	// the socket in its place, and exit without removing it.
	require.NoError(t, os.WriteFile(helper, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+record+"'\n"+
		"while [ ! -e '"+release+"' ]; do sleep 0.02; done\n"), 0700))
	go func() {
		for {
			if _, err := os.Stat(record); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: nativemenu.SocketPath(scope), Net: "unix"})
		if err == nil {
			listener.SetUnlinkOnClose(false)
			_ = listener.Close()
		}
		_ = os.WriteFile(release, nil, 0600)
	}()
	ran, err := runMenuHelperOnce(t.Context(), testutils.CreateTestLogger(), helper, scope)
	require.NoError(t, err)
	require.Less(t, ran, 10*time.Second)
	args, err := os.ReadFile(record)
	require.NoError(t, err)
	require.Equal(t, "--socket\n"+nativemenu.SocketPath(scope)+"\n", string(args))
	require.NoFileExists(t, nativemenu.SocketPath(scope), "the start process removes the helper's socket")
	require.Equal(t, 5*time.Second, menuHelperBackoff(time.Second))
	require.Equal(t, time.Second, menuHelperBackoff(time.Minute))
}

func TestUnitMenuHelperStopsWithStart(t *testing.T) {
	helper := filepath.Join(t.TempDir(), "helper")
	require.NoError(t, os.WriteFile(helper, []byte("#!/bin/sh\nexec sleep 30\n"), 0700))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := runMenuHelperOnce(ctx, testutils.CreateTestLogger(), helper, t.TempDir())
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		require.Error(t, err, "the helper ends by signal")
	case <-time.After(5 * time.Second):
		t.Fatal("the helper was not reaped after cancellation")
	}
}
