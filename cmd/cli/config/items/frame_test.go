//nolint:testpackage // Verify shared geometry across actual frame batches and reused popup contents.
package items

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitSharedFrameGeometry(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	for _, geometry := range [][2]int{{1, 9}, {3, 12}, {0, 0}} {
		t.Run(fmt.Sprintf("width=%d/radius=%d", geometry[0], geometry[1]), func(t *testing.T) {
			settings.Sketchybar = settings.Defaults()
			settings.Sketchybar.ItemBorderWidth = pointer(geometry[0])
			settings.Sketchybar.ItemRadius = pointer(geometry[1])
			defaults, err := Defaults(nil)
			require.NoError(t, err)
			requireFrameGeometry(t, defaults[0], "background", geometry)
			logger := testutils.CreateTestLogger()
			for _, widget := range []struct {
				item WentsketchyItem
				name string
			}{
				{NewCPUItem(logger, nil), cpuBracketName},
				{NewBatteryItem(logger, nil), batteryItemName + ".bracket"},
				{NewSensorsItem(logger, nil), sensorsBracketName},
			} {
				batches, initErr := widget.item.Init(t.Context(), sketchybar.PositionRight, nil)
				require.NoError(t, initErr)
				requireFrameGeometry(t, widgetSettings(t, batches, widget.name), "background", geometry)
				if widget.name == cpuBracketName {
					for _, track := range []string{cpuItemUserName, cpuItemSysName} {
						require.Contains(t, widgetSettings(t, batches, track), "background.border_width=0")
					}
				}
			}
			help, err := initAerospaceHelp(nil, sketchybar.PositionLeft)
			require.NoError(t, err)
			require.Contains(t, help[0], "background.drawing=off")
			require.Contains(t, help[0], "background.border_width=0")
			workspace := (AerospaceItem{}).workspaceBracketOptions(true, 1)
			requireFrameGeometry(t, workspace.ToArgs(), "background", geometry)
		})
	}
}

func requireFrameGeometry(t *testing.T, argv []string, prefix string, geometry [2]int) {
	t.Helper()
	require.Contains(t, argv, prefix+".border_width="+strconv.Itoa(geometry[0]))
	require.Contains(t, argv, prefix+".corner_radius="+strconv.Itoa(geometry[1]))
}
