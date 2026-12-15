//nolint:testpackage // Verify the native menu request through the shared popup fakes.
package items

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitNativeThemeMenuRequest(t *testing.T) {
	bar := &pointerTestBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{mainIconItemName: {}}},
		bounds: map[string][]popupwatch.Rect{mainIconItemName: {
			{X: 0, Y: 0, Width: 40, Height: 32}, {X: 1800, Y: 0, Width: 40, Height: 32},
		}}}
	pointer := func() (popupwatch.Pointer, bool) {
		return popupwatch.Pointer{Point: popupwatch.Point{X: 1810, Y: 12}}, true
	}
	entries, err := themeMenuItems(settings.Themes()[0].Name, settings.Styles()[0].Name)
	require.NoError(t, err)
	themeMenu, anchors := nativemenu.Menu{Host: mainIconItemName, Items: entries}, []string{mainIconItemName}
	require.ErrorIs(t, showNativeMenu(t.Context(), bar, themeMenu, anchors, pointer), ErrNativeMenuUnavailable)

	received := fakeMenuHelper(t, PopupScope(bar))
	require.NoError(t, showNativeMenu(t.Context(), bar, themeMenu, anchors, pointer))
	menu := <-received
	require.Equal(t, mainIconItemName, menu.Host)
	require.InDelta(t, 1800, menu.Anchor.X, 0, "the menu opens on the clicked display")
	require.False(t, menu.Bottom)
	require.Equal(t, nativemenu.Item{Title: "Theme", Header: true}, menu.Items[0])
	checked := 0
	for _, item := range menu.Items {
		if item.Header || item.Separator {
			continue
		}
		require.Contains(t, item.Command, ThemeMenuCommand)
		if item.Checked {
			checked++
		}
	}
	require.Equal(t, 2, checked, "one theme and one style are current")
	require.Len(t, menu.Items, len(settings.Themes())+len(settings.Styles())+3)
	require.True(t, strings.HasSuffix(menu.Items[1].Command, "'"+settings.Themes()[0].Name+"'"))
}

// fakeMenuHelper accepts one request like the Swift helper and returns it.
func fakeMenuHelper(t *testing.T, scope string) <-chan nativemenu.Menu {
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
		line, _ := bufio.NewReader(conn).ReadBytes('\n')
		var menu nativemenu.Menu
		_ = json.Unmarshal(line, &menu)
		received <- menu
		_, _ = conn.Write([]byte("ok\n"))
	}()
	return received
}

func TestUnitNativeMenuAnchorsOnClickedSegment(t *testing.T) {
	bar := &pointerTestBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{cpuItemPercentName: {}}},
		bounds: map[string][]popupwatch.Rect{
			cpuItemPercentName: {{X: 1500, Y: 0, Width: 40, Height: 32}},
			cpuItemSysName:     {{X: 1600, Y: 0, Width: 30, Height: 32}},
		}}
	received := fakeMenuHelper(t, PopupScope(bar))
	pointer := func() (popupwatch.Pointer, bool) {
		return popupwatch.Pointer{Point: popupwatch.Point{X: 1610, Y: 10}}, true
	}
	menu := nativemenu.Menu{Host: cpuItemPercentName, Items: []nativemenu.Item{{Title: "x"}},
		Refresh: &nativemenu.Refresh{Command: "true", IntervalMs: 2000}}
	require.NoError(t, showNativeMenu(t.Context(), bar, menu,
		[]string{cpuItemPercentName, cpuItemTopName, cpuItemUserName, cpuItemSysName}, pointer))
	sent := <-received
	require.InDelta(t, 1600, sent.Anchor.X, 0)
	require.Equal(t, menu.Refresh, sent.Refresh)
}

func TestUnitNativeProcessItems(t *testing.T) {
	var processes []process
	for index := range nativeProcessLimit + 5 {
		processes = append(processes, process{pid: index + 1, cpu: float64(100 - index), memory: 1.5, name: "App"})
	}
	entries := processItems(processes, nil)
	require.Len(t, entries, nativeProcessLimit+2, "a header, the column row and the busiest processes")
	require.Equal(t, nativemenu.Item{Title: "Processes · 45 · CPU ↓", Header: true}, entries[0])
	require.True(t, entries[1].Disabled)
	require.Equal(t, nativemenu.Item{Title: "      1   100.0    1.5  App", Monospace: true}, entries[2])
	require.Empty(t, entries[2].Command, "process rows are informational")
	failed := processItems(nil, errors.New("ps failed"))
	require.Equal(t, nativemenu.Item{Title: "Could not load processes", Disabled: true}, failed[len(failed)-1])
}

func TestUnitNativeProcessesSendsRefresh(t *testing.T) {
	bar := &pointerTestBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{cpuItemPercentName: {}}},
		bounds: map[string][]popupwatch.Rect{cpuItemPercentName: {{X: 1500, Y: 0, Width: 40, Height: 32}}}}
	received := fakeMenuHelper(t, PopupScope(bar))
	item := NewCPUItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(context.Context, string, ...string) (string, error) {
		return "7 12.5 1.0 Busy", nil
	}))
	require.NoError(t, item.NativeProcesses(t.Context(), bar))
	sent := <-received
	require.Equal(t, cpuItemPercentName, sent.Host)
	require.Contains(t, sent.Items[2].Title, "Busy")
	require.NotNil(t, sent.Refresh)
	require.Contains(t, sent.Refresh.Command, "'cpu-processes' '"+CPUProcessItemsAction+"'")
	require.Equal(t, nativeMenuRefresh, sent.Refresh.IntervalMs)
}

func TestUnitNativeCalendarRequest(t *testing.T) {
	bar := &pointerTestBar{processPopupBar: &processPopupBar{props: map[string]map[string]string{dateItemName: {}}},
		bounds: map[string][]popupwatch.Rect{dateItemName: {{X: 1700, Y: 0, Width: 120, Height: 32}}}}
	received := fakeMenuHelper(t, PopupScope(bar))
	now := time.Date(2026, time.December, 14, 9, 0, 0, 0, time.Local)
	item := NewDateItem(&dateClock{now: now})
	require.NoError(t, item.NativeCalendar(t.Context(), bar))
	sent := <-received
	require.Equal(t, []nativemenu.Item{{Title: "Monday, 14 December 2026", Header: true}, {Calendar: true}}, sent.Items)
	require.Nil(t, sent.Refresh)
}
