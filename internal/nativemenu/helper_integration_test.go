//go:build darwin && nativeintegration

package nativemenu_test

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

// The installed helper answers requests, toggles a menu it is showing, and
// removes its socket when stopped. Menus appear on screen, so this needs the
// dedicated session.
func TestNativeMenuHelperLifecycle(t *testing.T) {
	testutils.RequireNativeSession(t)
	path, err := nativemenu.HelperPath()
	require.NoError(t, err)
	if _, err := os.Stat(path); err != nil {
		t.Skip("install the helper with bun run menu:install")
	}
	scope := t.TempDir()
	socket, err := nativemenu.Prepare(scope)
	require.NoError(t, err)
	helper := exec.CommandContext(t.Context(), path, "--socket", socket)
	require.NoError(t, helper.Start())
	t.Cleanup(func() { _ = helper.Process.Kill(); _ = helper.Wait() })
	require.Eventually(t, func() bool { return nativemenu.Available(scope) }, 5*time.Second, 20*time.Millisecond)
	info, err := os.Stat(socket)
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0077)

	menu := nativemenu.Menu{Host: "test", Anchor: popupwatch.Rect{X: 40, Y: 0, Width: 30, Height: 32},
		Items: []nativemenu.Item{{Title: "Native menu test", Header: true}, {Title: "No action"}}}
	require.NoError(t, nativemenu.Show(t.Context(), scope, menu))
	// The same host again closes the open menu, as a second click on the bar would.
	require.NoError(t, nativemenu.Show(t.Context(), scope, menu))

	require.NoError(t, helper.Process.Signal(syscall.SIGTERM))
	require.NoError(t, helper.Wait())
	require.NoFileExists(t, socket)
}
