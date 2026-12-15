//nolint:testpackage // Exercise the theme picker through the shared popup fake.
package items

import (
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func TestUnitMainIconOpensThemeMenu(t *testing.T) {
	batches, err := NewMainIconItem().Init(t.Context(), "left", nil)
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "'theme-menu' 'toggle'")
}

func TestUnitFloatingThemeBar(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	theme, _ := settings.LookupTheme("glass")
	settings.Sketchybar = theme.Apply(settings.Defaults())
	batches, err := Bar(nil, "off")
	require.NoError(t, err)
	flat := Flatten(batches...)
	require.Contains(t, flat, "corner_radius=14")
	require.Contains(t, flat, "blur_radius=30")
	require.Contains(t, flat, "margin=8")
	batches, err = ShowBar(nil)
	require.NoError(t, err)
	require.Contains(t, Flatten(batches...), "y_offset=4")
}

func TestUnitDefaultFrameUsesThemeSurface(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	theme, _ := settings.LookupTheme("gruvbox")
	settings.Sketchybar = theme.Apply(settings.Defaults())
	batches, err := Defaults(nil)
	require.NoError(t, err)
	// Front app, date and Herdr inherit this frame; it must match the metric cards.
	require.Contains(t, Flatten(batches...), "background.color="+metricFrame().Color.Color)
}
