//nolint:testpackage // Exercise the theme picker through the shared popup fake.
package items

import (
	"strconv"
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
	require.Contains(t, flat, "popup.align=left")
}

func TestUnitThemeMenuFreshCallbacks(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	theme, _ := settings.LookupTheme("nord")
	settings.Sketchybar = theme.Apply(settings.Defaults())

	bar := &processPopupBar{props: map[string]map[string]string{"main_icon": {}, "main_icon.dismiss": {}}}
	require.NoError(t, NewMainIconItem().ThemeMenu(t.Context(), bar, "toggle"))
	require.Equal(t, "on", bar.props["main_icon"]["popup.drawing"])
	require.Equal(t, "nord  ·  Style: outlined", bar.props["main_icon.header"]["label"])
	for index, theme := range settings.Themes() {
		row := bar.props["main_icon.row."+string(rune('0'+index))]
		require.Contains(t, row["icon"], theme.Name)
		require.Equal(t, theme.Description, row["label"])
		require.Contains(t, row["click_script"], "'theme-menu' 'select' '"+theme.Name+"'")
		require.Equal(t, theme.Name == "nord", strings.HasPrefix(row["icon"], themeCurrentMarker), theme.Name)
	}
	require.Equal(t, "off", bar.props["main_icon.next"]["drawing"])
	require.Contains(t, bar.props["main_icon.close"]["click_script"], "'theme-menu' 'close'")

	require.NoError(t, NewMainIconItem().ThemeMenu(t.Context(), bar, "toggle"))
	require.Equal(t, "off", bar.props["main_icon"]["popup.drawing"])

	require.NoError(t, NewMainIconItem().ThemeMenu(t.Context(), bar, "toggle"))
	require.NoError(t, NewMainIconItem().CloseThemeMenu(t.Context(), bar))
	require.Equal(t, "off", bar.props["main_icon"]["popup.drawing"])

	delete(bar.props, "main_icon")
	require.NoError(t, NewMainIconItem().ThemeMenu(t.Context(), bar, "toggle"))
	require.NotContains(t, bar.props, "main_icon", "a stale callback must not recreate a removed host")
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

func TestUnitThemeMenuListsStyles(t *testing.T) {
	batches, err := themeMenuBatches("nord", "blocks")
	require.NoError(t, err)
	bar := &processPopupBar{props: map[string]map[string]string{}}
	require.NoError(t, bar.Run(t.Context(), Flatten(batches...)))
	heading := len(settings.Themes())
	require.Equal(t, "Style", bar.props["main_icon.row."+strconv.Itoa(heading)]["icon"])
	require.Empty(t, bar.props["main_icon.row."+strconv.Itoa(heading)]["click_script"])
	for index, style := range settings.Styles() {
		row := bar.props["main_icon.row."+strconv.Itoa(heading+1+index)]
		require.Contains(t, row["icon"], style.Name)
		require.Contains(t, row["click_script"], "'theme-menu' 'style' '"+style.Name+"'")
		require.Equal(t, style.Name == "blocks", strings.HasPrefix(row["icon"], themeCurrentMarker), style.Name)
	}
	require.LessOrEqual(t, heading+1+len(settings.Styles()), popupPageSize)
}
