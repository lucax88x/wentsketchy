package commands

import (
	"context"
	"errors"
	"log/slog"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
)

// nativeToggleAction opens or closes a popup in every popup command.
const nativeToggleAction = "toggle"

// tryNativeMenu reports whether show opened a native menu. Otherwise the
// caller opens the SketchyBar popup, so a missing helper only costs speed.
func tryNativeMenu(ctx context.Context, di *wentsketchy.Wentsketchy, action string, show func() error) bool {
	if !di.Config.Cfg.Popups.Native || action != nativeToggleAction {
		return false
	}
	err := show()
	if err == nil {
		return true
	}
	level := slog.LevelWarn
	if errors.Is(err, items.ErrNativeMenuUnavailable) {
		level = slog.LevelDebug
	}
	di.Logger.Log(ctx, level, "native menu failed; using the SketchyBar popup", "component", "native_menu", "error", err)
	return false
}
