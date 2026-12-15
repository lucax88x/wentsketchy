package items

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/homedir"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
)

// PopupWatcher supplements SketchyBar's exit events. All state changes happen in
// start's serial loop; ordinary callbacks only send updated native bounds.
type PopupWatcher struct {
	bar     sketchybar.API
	entries map[string]popupwatch.Entry
	// armed marks popups the pointer has entered since their last render.
	// A render can shrink a popup away from the pointer, such as a shorter
	// page after a click on Next; that alone must not count as leaving it.
	armed       map[string]bool
	pointer     func() (popupwatch.Pointer, bool)
	lastPressed bool
}

func NewPopupWatcher(bar sketchybar.API) *PopupWatcher {
	return &PopupWatcher{bar: bar, entries: make(map[string]popupwatch.Entry), armed: make(map[string]bool),
		pointer: popupwatch.Sample}
}

func popupWatchScope(bar sketchybar.API) string {
	if scoped, ok := bar.(interface{ PopupWatchScope() string }); ok {
		return scoped.PopupWatchScope()
	}
	dir, _ := homedir.Get()
	dir, _ = filepath.Abs(dir)
	name := os.Getenv("BAR_NAME")
	if name == "" {
		name = "sketchybar"
	}
	return dir + "\x00" + name
}

// PopupScope identifies this SketchyBar instance for popup sockets.
func PopupScope(bar sketchybar.API) string { return popupWatchScope(bar) }

func (watcher *PopupWatcher) Listen(ctx context.Context, events chan<- popupwatch.Entry) error {
	return popupwatch.Listen(ctx, popupWatchScope(watcher.bar), events)
}

func (watcher *PopupWatcher) Update(entry popupwatch.Entry) {
	if entry.Host != cpuItemPercentName && entry.Host != aerospaceHelpName && entry.Host != dateItemName &&
		entry.Host != wifiItemName && !isHerdrHost(entry.Host) {
		return
	}
	if entry.Width > 0 && entry.Width <= 4096 && len(entry.Bounds) > 0 {
		watcher.entries[entry.Host] = entry
		watcher.armed[entry.Host] = false
	}
}

func (watcher *PopupWatcher) Active() bool { return watcher != nil && len(watcher.entries) > 0 }

func containsPointer(bounds []popupwatch.Rect, point popupwatch.Point) bool {
	return slices.ContainsFunc(bounds, func(rect popupwatch.Rect) bool { return rect.Contains(point) })
}

// Check is cheap while the pointer stays inside: no commands or data queries.
// A pointer exit after entering, or any mouse press, rechecks native bounds
// under the widget's lock.
func (watcher *PopupWatcher) Check(ctx context.Context, inventory func(context.Context) (query.Bar, error)) error {
	if len(watcher.entries) == 0 {
		return nil
	}
	pointer, available := watcher.pointer()
	if !available {
		return nil
	}
	clicked := pointer.Pressed && !watcher.lastPressed
	watcher.lastPressed = pointer.Pressed
	for host, entry := range watcher.entries {
		if containsPointer(entry.Bounds, pointer.Point) {
			watcher.armed[host] = true
			if !clicked {
				continue
			}
		}
		if !clicked && !watcher.armed[host] {
			continue
		}
		lock := popupLocker(withPopupLock)
		if isHerdrHost(host) {
			lock = herdr.WithLock
		}
		if err := lock(ctx, func() error { return watcher.checkPopup(ctx, entry, inventory) }); err != nil {
			return err
		}
	}
	return nil
}

func (watcher *PopupWatcher) checkPopup(
	ctx context.Context, entry popupwatch.Entry, inventory func(context.Context) (query.Bar, error),
) error {
	if inventory == nil {
		inventory = watcher.bar.QueryBar
	}
	state, err := inventory(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(state.Items, entry.Host) {
		watcher.forget(entry.Host)
		return nil
	}
	visible, err := watcher.bar.PopupVisible(ctx, entry.Host)
	if err != nil {
		return err
	}
	if !visible {
		watcher.forget(entry.Host)
		return nil
	}
	view := newPopup(entry.Host, 1)
	view.keyWidth, view.valueWidth = entry.Width, 0
	bounds, err := view.pointerBounds(ctx, watcher.bar)
	if err != nil {
		return err
	}
	entry.Bounds = bounds
	watcher.entries[entry.Host] = entry
	pointer, available := watcher.pointer()
	if !available || containsPointer(bounds, pointer.Point) {
		return nil
	}
	if err := watcher.bar.Run(ctx, Flatten(view.close(nil)...)); err != nil {
		return err
	}
	watcher.forget(entry.Host)
	return nil
}

func (view popupView) pointerBounds(ctx context.Context, bar sketchybar.API) ([]popupwatch.Rect, error) {
	body, err := bar.ItemBounds(ctx, view.host+".body")
	if err != nil {
		return nil, err
	}
	for index := range body {
		body[index].Y--
		body[index].Width = float64(view.keyWidth + view.valueWidth + 1)
		body[index].Height += 2
	}
	anchors := []string{view.host}
	if view.host == cpuItemPercentName {
		anchors = []string{cpuItemPercentName, cpuItemTopName, cpuItemUserName, cpuItemSysName}
	}
	if view.host == wifiItemName {
		anchors = []string{wifiItemName, wifiDetailName}
	}
	for _, name := range anchors {
		bounds, err := bar.ItemBounds(ctx, name)
		if err != nil {
			return nil, err
		}
		body = append(body, bounds...)
	}
	return body, nil
}

func (view popupView) notifyPointer(ctx context.Context, bar sketchybar.API) {
	scope := popupWatchScope(bar)
	if !popupwatch.Available(scope) {
		return // Standalone callbacks retain SketchyBar's native exit handling.
	}
	bounds, err := view.pointerBounds(ctx, bar)
	if err != nil || len(bounds) == 0 {
		return
	}
	// Notifications are best effort; rendering must not depend on the watcher.
	_ = popupwatch.Notify(ctx, scope, popupwatch.Entry{Host: view.host,
		Width: view.keyWidth + view.valueWidth, Bounds: bounds})
}

func (watcher *PopupWatcher) forget(host string) {
	delete(watcher.entries, host)
	delete(watcher.armed, host)
}
