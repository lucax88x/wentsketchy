package items

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

// NativeMenu opens Apple's chooser; macOS handles joining networks and passwords.
func (item WiFiItem) NativeMenu(ctx context.Context, bar sketchybar.API) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := withPopupLock(ctx, func() error {
		state, err := bar.QueryBar(ctx)
		if err != nil {
			return err
		}
		if !slices.Contains(state.Items, wifiItemName) {
			return errors.New("wifi: widget is no longer present")
		}
		return bar.Run(ctx, Flatten(wifiDetailsPopup().close(nil)...))
	}); err != nil {
		return err
	}
	return openMenuExtra(ctx, item.command, "com.apple.menuextra.wifi", "wifi", "Wi-Fi")
}
