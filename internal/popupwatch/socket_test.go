package popupwatch_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/stretchr/testify/require"
)

func TestUnitPointerNotificationLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	scope := t.TempDir()
	events, done := make(chan popupwatch.Entry, 1), make(chan error, 1)
	go func() { done <- popupwatch.Listen(ctx, scope, events) }()
	require.Eventually(t, func() bool {
		info, err := os.Stat(popupwatch.SocketPath(scope))
		return err == nil && info.Mode()&os.ModeSocket != 0 && info.Mode().Perm() == 0600
	}, time.Second, time.Millisecond)
	info, err := os.Stat(popupwatch.SocketPath(scope))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	require.False(t, popupwatch.Available(scope+"-other-bar"))
	entry := popupwatch.Entry{Host: "cpu.percent", Width: 540, Bounds: []popupwatch.Rect{{X: 10, Y: 20, Width: 541, Height: 432}}}
	require.NoError(t, popupwatch.Notify(ctx, scope, entry))
	select {
	case received := <-events:
		require.Equal(t, entry, received)
	case <-time.After(time.Second):
		t.Fatal("pointer notification not received")
	}
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("pointer listener did not shut down")
	}
	require.NoFileExists(t, popupwatch.SocketPath(scope))
}
