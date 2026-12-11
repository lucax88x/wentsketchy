package aerospace_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitAerospaceQueryTimeout(t *testing.T) {
	dir := t.TempDir()
	// Replace the process so cancellation kills the hanging command without leaving a child.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0700))
	t.Setenv("PATH", dir)
	logger := testutils.CreateTestLogger()
	api := aerospace.NewAPI(logger, command.NewCommand(logger))

	t.Run("unresponsive server", func(t *testing.T) {
		// A longer parent deadline also bounds this regression test if the API timeout breaks.
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		start := time.Now()
		_, err := api.FullWorkspaces(ctx)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.NoError(t, ctx.Err(), "the API must enforce its own deadline")
		require.Less(t, time.Since(start), 8*time.Second)
	})

	t.Run("earlier caller deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, err := api.FullWindows(ctx)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, time.Since(start), 2*time.Second)
	})

	t.Run("caller cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := api.FocusedWindow(ctx)
		require.ErrorIs(t, err, context.Canceled)
	})
}
