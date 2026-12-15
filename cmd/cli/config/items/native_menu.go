package items

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/homedir"
	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// ErrNativeMenuUnavailable means the Wentsketchy Menu helper is not running,
// so a widget's menu cannot open.
var ErrNativeMenuUnavailable = errors.New("native menu helper unavailable")

// menuToggleAction opens a widget's menu; a second request for it closes it.
const menuToggleAction = "toggle"

// MenuToggleAction is the action every widget menu command accepts.
const MenuToggleAction = menuToggleAction

func menuScope(bar sketchybar.API) string {
	if scoped, ok := bar.(interface{ MenuScope() string }); ok {
		return scoped.MenuScope()
	}
	dir, _ := homedir.Get()
	dir, _ = filepath.Abs(dir)
	// SketchyBar hands start the resolved path, while a terminal may use a
	// symlink to it (/var vs /private/var, or a dotfiles link): both must
	// reach the same helper.
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	name := os.Getenv("BAR_NAME")
	if name == "" {
		name = "sketchybar"
	}
	return dir + "\x00" + name
}

// MenuScope identifies this SketchyBar instance for the menu helper's socket.
func MenuScope(bar sketchybar.API) string { return menuScope(bar) }

// nativeMenuRefresh paces live menus such as the process list.
const nativeMenuRefresh = 2000

// nativeProcessLimit keeps a live process menu small enough to refresh smoothly.
const nativeProcessLimit = 40

// showNativeMenu opens menu under the clicked one of anchors, on the display
// that was clicked. Anchors are the SketchyBar items that open this menu.
func showNativeMenu(
	ctx context.Context, bar sketchybar.API, menu nativemenu.Menu, anchors []string,
	pointer func() (popupwatch.Pointer, bool),
) error {
	scope := menuScope(bar)
	if !nativemenu.Available(scope) {
		return ErrNativeMenuUnavailable
	}
	state, err := bar.QueryBar(ctx)
	if err != nil {
		return err
	}
	var bounds []popupwatch.Rect
	for _, name := range anchors {
		rects, err := bar.ItemBounds(ctx, name)
		if err != nil {
			return err
		}
		bounds = append(bounds, rects...)
	}
	at, available := pointer()
	anchor, found := nativemenu.Anchor(bounds, at.Point, available)
	if !found {
		return ErrNativeMenuUnavailable
	}
	menu.Anchor, menu.Bottom = anchor, state.Position == "bottom"
	return nativemenu.Show(ctx, scope, menu)
}

// NativeThemeMenu shows the theme picker as a native menu.
func (i MainIconItem) NativeThemeMenu(ctx context.Context, bar sketchybar.API) error {
	entries, err := themeMenuItems(settings.Sketchybar.Theme, settings.Sketchybar.Style.Name)
	if err != nil {
		return err
	}
	return showNativeMenu(ctx, bar, nativemenu.Menu{Host: mainIconItemName, Items: entries},
		[]string{mainIconItemName}, popupwatch.Sample)
}

func themeMenuItems(currentTheme, currentStyle string) ([]nativemenu.Item, error) {
	entries := []nativemenu.Item{{Title: "Theme", Header: true}}
	for _, theme := range settings.Themes() {
		command, err := args.BuildCommand(ThemeMenuCommand, ThemeSelectAction, theme.Name)
		if err != nil {
			return nil, err
		}
		entries = append(entries, nativemenu.Item{Title: theme.Name, Subtitle: theme.Description,
			Command: command, Checked: theme.Name == currentTheme})
	}
	entries = append(entries, nativemenu.Item{Separator: true}, nativemenu.Item{Title: "Frames and borders", Header: true})
	for _, style := range settings.Styles() {
		command, err := args.BuildCommand(ThemeMenuCommand, StyleSelectAction, style.Name)
		if err != nil {
			return nil, err
		}
		entries = append(entries, nativemenu.Item{Title: style.Name, Subtitle: style.Description,
			Command: command, Checked: style.Name == currentStyle})
	}
	return entries, nil
}

// NativeCalendar shows today's date above the system month view.
func (item DateItem) NativeCalendar(ctx context.Context, bar sketchybar.API) error {
	entries := []nativemenu.Item{
		{Title: item.clock.Now().Format("Monday, 2 January 2006"), Header: true},
		{Calendar: true},
	}
	return showNativeMenu(ctx, bar, nativemenu.Menu{Host: dateItemName, Items: entries},
		[]string{dateItemName}, popupwatch.Sample)
}

// NativeProcesses shows the busiest processes, refreshed while the menu is open.
func (i CPUItem) NativeProcesses(ctx context.Context, bar sketchybar.API) error {
	entries, err := i.NativeProcessItems(ctx)
	if err != nil {
		return err
	}
	command, err := args.BuildCommand("cpu-processes", CPUProcessItemsAction)
	if err != nil {
		return err
	}
	return showNativeMenu(ctx, bar, nativemenu.Menu{Host: cpuItemPercentName, Items: entries,
		Refresh: &nativemenu.Refresh{Command: command, IntervalMs: nativeMenuRefresh}},
		[]string{cpuItemPercentName, cpuItemTopName, cpuItemUserName, cpuItemSysName}, popupwatch.Sample)
}

// CPUProcessItemsAction prints the native process rows for the helper's refresh.
const CPUProcessItemsAction = "items"

// NativeProcessItems takes a fresh process snapshot. A failed snapshot
// becomes a row, so an open menu shows the problem instead of going stale.
func (i CPUItem) NativeProcessItems(ctx context.Context) ([]nativemenu.Item, error) {
	collectCtx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	out, err := i.command.Run(collectCtx, "ps", "-A", "-r", "-c", "-o", "pid=,%cpu=,%mem=,comm=")
	var processes []process
	if err == nil {
		processes, err = parseProcesses(out)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		i.logger.WarnContext(ctx, "cpu: process list unavailable", "program", "ps", "operation", "process_list", "error", err)
	}
	return processItems(processes, err), nil
}

func processItems(processes []process, queryErr error) []nativemenu.Item {
	title := fmt.Sprintf("Processes · %d · CPU ↓", len(processes))
	entries := []nativemenu.Item{{Title: title, Header: true},
		{Title: fmt.Sprintf("%7s  %6s  %5s  %s", "PID", "CPU %", "MEM %", "Process"), Monospace: true, Disabled: true}}
	if queryErr != nil {
		return append(entries, nativemenu.Item{Title: "Could not load processes", Disabled: true})
	}
	for index, process := range processes {
		if index == nativeProcessLimit {
			break
		}
		entries = append(entries, nativemenu.Item{Monospace: true,
			Title: fmt.Sprintf("%7d  %6.1f  %5.1f  %s", process.pid, process.cpu, process.memory, process.name)})
	}
	return entries
}
