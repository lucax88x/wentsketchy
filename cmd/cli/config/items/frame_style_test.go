//nolint:testpackage // Verify how each frame style renders shared widget frames.
package items

import (
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/stretchr/testify/require"
)

func useAppearance(t *testing.T, theme, style string) {
	t.Helper()
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	resolvedTheme, ok := settings.LookupTheme(theme)
	require.True(t, ok)
	resolvedStyle, ok := settings.LookupStyle(style)
	require.True(t, ok)
	settings.Sketchybar = resolvedStyle.Apply(resolvedTheme.Apply(settings.Defaults()))
}

func TestUnitCardFrameStyles(t *testing.T) {
	for _, tc := range []struct {
		style             string
		border, radius    int
		color             string
		height, yOffset   *int
		bracketDrawingOff bool
	}{
		{style: "outlined", border: 1, radius: 3, color: "0xff3c3836"},
		{style: "borderless", border: 0, radius: 3, color: "0xff3c3836"},
		{style: "blocks", border: 0, radius: 0, color: "0xff3c3836"},
		{style: "underline", border: 0, radius: 1, color: "0xff504945", height: pointer(2), yOffset: pointer(-13)},
		{style: "merged", border: 0, radius: 1, color: colors.Transparent, height: pointer(2), yOffset: pointer(-13),
			bracketDrawingOff: true},
	} {
		t.Run(tc.style, func(t *testing.T) {
			useAppearance(t, "gruvbox", tc.style)
			frame := metricFrame()
			if tc.bracketDrawingOff {
				require.Equal(t, drawingOff, frame.Drawing)
				return
			}
			require.Equal(t, tc.border, *frame.Border.Width)
			require.Equal(t, tc.radius, *frame.CornerRadius)
			require.Equal(t, tc.color, frame.Color.Color)
			if tc.height != nil {
				require.Equal(t, *tc.height, *frame.Height)
				require.Equal(t, *tc.yOffset, *frame.YOffset)
			}
		})
	}
}

func TestUnitLinedStylesUnderlineFocusedWorkspace(t *testing.T) {
	useAppearance(t, "gruvbox", "merged")
	workspace := settings.Sketchybar.Aerospace
	require.Equal(t, colors.Transparent, workspace.WorkspaceBackgroundColor)
	require.Equal(t, "0xfffabd2f", workspace.WorkspaceFocusedBackgroundColor)
	require.Equal(t, settings.Sketchybar.LabelColor, workspace.WorkspaceFocusedColor)
	require.Equal(t, drawingOff, (AerospaceItem{}).workspaceBracketOptions(true, 3).Background.Drawing)
	batches, err := Defaults(nil)
	require.NoError(t, err)
	flat := Flatten(batches...)
	require.Contains(t, flat, "background.height=2")
	require.Contains(t, flat, "background.y_offset=-11")
}

func TestUnitMergedStripCoversPosition(t *testing.T) {
	batches := Batches{
		{"--add", "item", "main_icon", "left", "--set", "main_icon", "drawing=on"},
		{"--add", "item", "date", "right"},
		{"--add", "graph", "cpu.user", "left", "32"},
		{"--add", "alias", "Control Center,WiFi", "left"},
		{"--add", "item", "main_icon.row.0", "popup.main_icon"},
		{"--add", "bracket", "cpu.bracket", "cpu.user"},
	}
	members := AddedItems(batches, sketchybar.PositionLeft)
	require.Equal(t, []string{"main_icon", "cpu.user", "Control Center,WiFi"}, members)

	useAppearance(t, "nord", "outlined")
	require.Empty(t, MergedStrip(nil, sketchybar.PositionLeft, members))

	useAppearance(t, "nord", "merged")
	strip := strings.Join(Flatten(MergedStrip(nil, sketchybar.PositionLeft, members)...), " ")
	require.Contains(t, strip, "--add bracket style.strip.left main_icon cpu.user")
	require.Contains(t, strip, "background.color=0xff2e3440")
	require.Equal(t, colors.Transparent, settings.Sketchybar.BarBackgroundColor)
}

func TestUnitBlocksStyleIconBlocks(t *testing.T) {
	useAppearance(t, "nord", "blocks")
	primary := metricText(metricCard{name: "cpu", icon: "x"}, false)
	require.Equal(t, "on", primary.Icon.Background.Drawing)
	require.Equal(t, settings.Sketchybar.Palette.Orange, primary.Icon.Background.Color.Color)
	require.Equal(t, settings.Sketchybar.OnAccentColor, primary.Icon.Color.Color)
	require.Equal(t, 8, *primary.Icon.Padding.Right)
	secondary := metricText(metricCard{name: "cpu", icon: "x"}, true)
	require.Empty(t, secondary.Icon.Background.Drawing, "the overlay row keeps a transparent icon")
	require.Equal(t, 8, *secondary.Icon.Padding.Right, "both rows share the text anchor")
	require.Equal(t, settings.Sketchybar.OnAccentColor, cardIconColor(settings.Sketchybar.IconColor))

	useAppearance(t, "nord", "outlined")
	require.Empty(t, metricText(metricCard{name: "cpu", icon: "x"}, false).Icon.Background.Drawing)
	require.Equal(t, "0xff123456", cardIconColor("0xff123456"))
}
