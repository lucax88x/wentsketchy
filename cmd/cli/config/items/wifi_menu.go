package items

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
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
	_, err := item.command.Run(ctx, "/usr/bin/osascript", "-e", wifiMenuScript)
	if err == nil {
		return nil
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return fmt.Errorf("wifi: could not open native menu; enable the macOS Wi-Fi menu item and allow Accessibility/"+
			"System Events automation for the launcher: %s: %w", strings.TrimSpace(string(exitError.Stderr)), err)
	}
	return fmt.Errorf("wifi: open native menu: %w", err)
}

// MenuBarAgent owns nested menu extras on newer macOS releases. Older versions
// expose them through ControlCenter or SystemUIServer. Match the AX identifier
// rather than a localized label, menu index, or screen coordinate.
const wifiMenuScript = `tell application "System Events"
    repeat with processName in {"MenuBarAgent", "ControlCenter", "SystemUIServer"}
        if exists application process processName then
            tell application process processName
                repeat with barRef in menu bars
                    set allElements to entire contents of barRef
                    repeat with elementRef in allElements
                        set itemIdentifier to ""
                        try
                            set itemIdentifier to value of attribute "AXIdentifier" of elementRef
                        end try
                        if (itemIdentifier as text) is "com.apple.menuextra.wifi" then
                            perform action "AXPress" of elementRef
                            return
                        end if
                    end repeat
                end repeat
            end tell
        end if
    end repeat
    error "Wi-Fi menu item not found. Enable Wi-Fi in the macOS menu bar." number 1001
end tell`
