package config_test

import (
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func TestUnitCatalogListsThemesAndStyles(t *testing.T) {
	catalog := config.NewCatalog()
	require.Len(t, catalog.Themes, len(settings.ThemeNames()))
	require.Len(t, catalog.Styles, len(settings.StyleNames()))
	for _, theme := range catalog.Themes {
		for _, color := range []string{theme.Background, theme.Surface, theme.Border, theme.Foreground, theme.Accent} {
			require.Regexp(t, `^0x[0-9a-f]{8}$`, color, theme.Name)
		}
	}
	require.Equal(t, []string{"left", "left_notch", "center", "right_notch", "right"}, catalog.Positions)
}

func TestUnitCatalogWidgetsAreDescribed(t *testing.T) {
	seen := map[string]bool{}
	for _, widget := range config.Widgets() {
		require.NotEmpty(t, widget.Summary, widget.Name)
		require.False(t, seen[widget.Name], "duplicate %s", widget.Name)
		seen[widget.Name] = true
	}
}
