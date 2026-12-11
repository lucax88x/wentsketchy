package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
)

type ColorOverrides struct {
	Background                   *string `yaml:"background"`
	UnfocusedWorkspaceBackground *string `yaml:"unfocused_workspace_background"`
	Border                       *string `yaml:"border"`
	Foreground                   *string `yaml:"foreground"`
	MutedForeground              *string `yaml:"muted_foreground"`
	FocusedForeground            *string `yaml:"focused_foreground"`
}

func (c ColorOverrides) Validate() error {
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"background", c.Background},
		{"unfocused_workspace_background", c.UnfocusedWorkspaceBackground},
		{"border", c.Border},
		{"foreground", c.Foreground},
		{"muted_foreground", c.MutedForeground},
		{"focused_foreground", c.FocusedForeground},
	} {
		if field.value == nil {
			continue
		}
		value := *field.value
		_, err := strconv.ParseUint(strings.TrimPrefix(value, "0x"), 16, 32)
		if len(value) != 10 || !strings.HasPrefix(value, "0x") || err != nil {
			return fmt.Errorf("config: colors.%s must be a quoted 0xAARRGGBB color, got %q", field.name, value)
		}
	}
	return nil
}

// Apply returns settings with only the configured colors replaced.
func (c ColorOverrides) Apply(base settings.Settings) settings.Settings {
	if c.Background != nil {
		base.BarBackgroundColor = *c.Background
	}
	if c.UnfocusedWorkspaceBackground != nil {
		base.Aerospace.WorkspaceBackgroundColor = *c.UnfocusedWorkspaceBackground
	}
	if c.Border != nil {
		base.ItemBorderColor = *c.Border
		base.Aerospace.WorkspaceBorderColor = *c.Border
		base.Aerospace.WorkspaceFocusedBorderColor = *c.Border
	}
	if c.Foreground != nil {
		base.IconColor = *c.Foreground
		base.LabelColor = *c.Foreground
	}
	if c.MutedForeground != nil {
		base.Aerospace.WorkspaceColor = *c.MutedForeground
		base.Aerospace.WindowColor = *c.MutedForeground
	}
	if c.FocusedForeground != nil {
		base.Aerospace.WorkspaceFocusedColor = *c.FocusedForeground
		base.Aerospace.WindowFocusedColor = *c.FocusedForeground
	}
	return base
}
