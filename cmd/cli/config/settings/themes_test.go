package settings_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func requireColor(t *testing.T, field, value string) {
	t.Helper()
	_, err := strconv.ParseUint(strings.TrimPrefix(value, "0x"), 16, 32)
	require.True(t, len(value) == 10 && strings.HasPrefix(value, "0x") && err == nil, "%s: %q", field, value)
}

func TestUnitThemesAreCompleteAndUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, theme := range settings.Themes() {
		require.False(t, seen[theme.Name], "duplicate theme %s", theme.Name)
		seen[theme.Name] = true
		require.NotEmpty(t, theme.Description)
		resolved := theme.Apply(settings.Defaults())
		require.Equal(t, theme.Name, resolved.Theme)
		for field, value := range map[string]string{
			"bar": resolved.BarBackgroundColor, "bar border": resolved.BarBorderColor,
			"border": resolved.ItemBorderColor, "label": resolved.LabelColor, "icon": resolved.IconColor,
			"red": resolved.Palette.Red, "green": resolved.Palette.Green, "blue": resolved.Palette.Blue,
			"yellow": resolved.Palette.Yellow, "orange": resolved.Palette.Orange, "magenta": resolved.Palette.Magenta,
			"workspace": resolved.Aerospace.WorkspaceBackgroundColor, "focused": resolved.Aerospace.WorkspaceFocusedBackgroundColor,
			"focused label": resolved.Aerospace.WorkspaceFocusedColor, "window": resolved.Aerospace.WindowColor,
			"focused window": resolved.Aerospace.WindowFocusedColor,
		} {
			requireColor(t, theme.Name+" "+field, value)
		}
		for index, value := range resolved.Palette.Battery {
			requireColor(t, theme.Name+" battery "+strconv.Itoa(index), value)
		}
		if theme.Name != settings.DefaultTheme {
			requireColor(t, theme.Name+" surface", resolved.SurfaceColor)
		}
	}
	require.True(t, seen[settings.DefaultTheme])
	require.GreaterOrEqual(t, len(seen), 6)
}

func TestUnitDefaultThemeKeepsDefaults(t *testing.T) {
	theme, ok := settings.LookupTheme(settings.DefaultTheme)
	require.True(t, ok)
	require.Equal(t, settings.Defaults(), theme.Apply(settings.Defaults()))
}

func TestUnitThemeLookupAndGeometry(t *testing.T) {
	theme, ok := settings.LookupTheme("  Tokyo-Night\n")
	require.True(t, ok)
	resolved := theme.Apply(settings.Defaults())
	require.Equal(t, 8, *resolved.BarMargin, "floating themes inset the bar")
	require.Positive(t, *resolved.BarCornerRadius)
	require.Positive(t, *resolved.BarYOffset)

	theme, ok = settings.LookupTheme("nord")
	require.True(t, ok)
	resolved = theme.Apply(settings.Defaults())
	require.Zero(t, *resolved.BarMargin, "solid themes span the screen")
	require.Equal(t, "0xff2e3440", resolved.BarBackgroundColor)

	_, ok = settings.LookupTheme("missing")
	require.False(t, ok)
}
