//go:build darwin && !cgo

//nolint:testpackage // Exercise the selected fallback through an injected runner.
package cpustats

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type fallbackRunner func(context.Context, string, ...string) (string, error)

func (fn fallbackRunner) Run(ctx context.Context, name string, argv ...string) (string, error) {
	return fn(ctx, name, argv...)
}

func TestUnitFallbackRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	load, err := Read(ctx, fallbackRunner(func(got context.Context, name string, argv ...string) (string, error) {
		require.Equal(t, ctx, got)
		require.Equal(t, "top", name)
		require.Equal(t, []string{"-l", "1", "-n", "0", "-F", "-R"}, argv)
		return "CPU usage: 20% user, 10% sys, 70% idle", nil
	}))
	require.NoError(t, err)
	require.Equal(t, Load{User: 20, System: 10, Idle: 70}, load)
	cancel()
	_, err = Read(ctx, fallbackRunner(func(ctx context.Context, _ string, _ ...string) (string, error) {
		return "", ctx.Err()
	}))
	require.ErrorIs(t, err, context.Canceled)
}
