package nativemenu_test

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/stretchr/testify/require"
)

// fakeHelper answers one request like the Swift helper and returns what it read.
func fakeHelper(t *testing.T, scope, reply string) <-chan nativemenu.Menu {
	t.Helper()
	path, err := nativemenu.Prepare(scope)
	require.NoError(t, err)
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close(); _ = nativemenu.Remove(path) })
	received := make(chan nativemenu.Menu, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil {
			return
		}
		var menu nativemenu.Menu
		if json.Unmarshal(line, &menu) == nil {
			received <- menu
		}
		_, _ = conn.Write([]byte(reply + "\n"))
	}()
	return received
}

func TestUnitNativeMenuShowRoundTrip(t *testing.T) {
	scope := t.TempDir()
	received := fakeHelper(t, scope, "ok")
	require.True(t, nativemenu.Available(scope))
	menu := nativemenu.Menu{Host: "main_icon", Anchor: popupwatch.Rect{X: 10, Y: 0, Width: 30, Height: 32},
		Items: []nativemenu.Item{{Title: "Theme", Header: true}, {Title: "dark", Command: "true", Checked: true}}}
	require.NoError(t, nativemenu.Show(t.Context(), scope, menu))
	require.Equal(t, menu, <-received)
}

func TestUnitNativeMenuShowReportsHelperErrors(t *testing.T) {
	scope := t.TempDir()
	fakeHelper(t, scope, "invalid request: bad json")
	require.ErrorContains(t, nativemenu.Show(t.Context(), scope, nativemenu.Menu{Host: "x"}), "invalid request")
	require.Error(t, nativemenu.Show(t.Context(), t.TempDir(), nativemenu.Menu{Host: "x"}), "no helper listens")
	require.False(t, nativemenu.Available(t.TempDir()))
}

func TestUnitNativeMenuPrepareKeepsOtherFiles(t *testing.T) {
	scope := t.TempDir()
	path := nativemenu.SocketPath(scope)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	require.NoError(t, os.WriteFile(path, []byte("not a socket"), 0600))
	t.Cleanup(func() { _ = os.Remove(path) })
	_, err := nativemenu.Prepare(scope)
	require.ErrorContains(t, err, "not a socket")
	require.FileExists(t, path)
	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0077)
}

func TestUnitNativeMenuAnchorFollowsPointer(t *testing.T) {
	left := popupwatch.Rect{X: 0, Y: 0, Width: 30, Height: 32}
	right := popupwatch.Rect{X: 2000, Y: 0, Width: 30, Height: 32}
	anchor, ok := nativemenu.Anchor([]popupwatch.Rect{left, right}, popupwatch.Point{X: 2010, Y: 10}, true)
	require.True(t, ok)
	require.Equal(t, right, anchor)
	anchor, ok = nativemenu.Anchor([]popupwatch.Rect{left, right}, popupwatch.Point{}, false)
	require.True(t, ok)
	require.Equal(t, left, anchor)
	_, ok = nativemenu.Anchor(nil, popupwatch.Point{}, true)
	require.False(t, ok)
}
