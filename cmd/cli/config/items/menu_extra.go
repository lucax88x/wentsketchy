package items

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/lucax88x/wentsketchy/internal/command"
)

// openMenuExtra presses a native macOS menu bar item so macOS shows its own menu.
// MenuBarAgent owns nested menu extras on newer macOS releases. Older versions
// expose them through ControlCenter or SystemUIServer. Match the AX identifier
// rather than a localized label, menu index, or screen coordinate.
func openMenuExtra(ctx context.Context, runner command.Runner, identifier, widget, title string) error {
	_, err := runner.Run(ctx, "/usr/bin/osascript", "-e", menuExtraScript(identifier, title))
	if err == nil {
		return nil
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return fmt.Errorf("%s: could not open native menu; enable the macOS %s menu item and allow Accessibility/"+
			"System Events automation for the launcher: %s: %w", widget, title, strings.TrimSpace(string(exitError.Stderr)), err)
	}
	return fmt.Errorf("%s: open native menu: %w", widget, err)
}

func menuExtraScript(identifier, title string) string {
	return `tell application "System Events"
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
                        if (itemIdentifier as text) is "` + identifier + `" then
                            perform action "AXPress" of elementRef
                            return
                        end if
                    end repeat
                end repeat
            end tell
        end if
    end repeat
    error "` + title + ` menu item not found. Enable ` + title + ` in the macOS menu bar." number 1001
end tell`
}
