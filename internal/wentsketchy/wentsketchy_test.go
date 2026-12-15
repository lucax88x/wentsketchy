package wentsketchy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/clock"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/stretchr/testify/require"
)

func TestUnitInitializationLoadsColorsAndBorders(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	dir := t.TempDir()
	t.Setenv("CONFIG_DIR", dir)
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("colors:\n  foreground: \"0xff1e1e2e\"\n  background: \"0xff181926\"\n"+
		"border:\n  width: 3\n  radius: 12\n"), 0600))
	_, err := wentsketchy.NewWentsketchy(t.Context(), testutils.CreateTestLogger(), clock.NewSystemCock())
	require.NoError(t, err)
	require.Equal(t, "0xff1e1e2e", settings.Sketchybar.LabelColor)
	require.Equal(t, "0xff1e1e2e", settings.Sketchybar.IconColor)
	require.Equal(t, "0xff181926", settings.Sketchybar.BarBackgroundColor)
	require.Equal(t, 3, *settings.Sketchybar.ItemBorderWidth)
	require.Equal(t, 12, *settings.Sketchybar.ItemRadius)

	// The common start/update initialization must resolve each configuration from defaults.
	require.NoError(t, os.WriteFile(path, []byte("left: [aerospace]\n"), 0600))
	_, err = wentsketchy.NewWentsketchy(t.Context(), testutils.CreateTestLogger(), clock.NewSystemCock())
	require.NoError(t, err)
	require.Equal(t, settings.Defaults(), settings.Sketchybar)
}

func TestUnitInitializationRegistersAliases(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	for _, tc := range []struct {
		name, yaml string
		wantErr    bool
	}{
		{"custom", "aliases:\n  maccy: \"Maccy\"\nright: [maccy]\n", false},
		{"collides with widget", "aliases:\n  wifi: \"Maccy\"\n", true},
		{"empty menu item", "aliases:\n  maccy: \"\"\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CONFIG_DIR", dir)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(tc.yaml), 0600))
			di, err := wentsketchy.NewWentsketchy(t.Context(), testutils.CreateTestLogger(), clock.NewSystemCock())
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			for _, name := range di.Config.Cfg.Right {
				require.Contains(t, di.Config.IndexedItems, name)
			}
		})
	}
}

// install.zsh and the Pages gallery list widgets from the catalog, so it must
// name every built-in widget the registry knows.
func TestUnitCatalogMatchesRegistry(t *testing.T) {
	original := settings.Sketchybar
	t.Cleanup(func() { settings.Sketchybar = original })
	dir := t.TempDir()
	t.Setenv("CONFIG_DIR", dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("left: [date]\n"), 0600))
	di, err := wentsketchy.NewWentsketchy(t.Context(), testutils.CreateTestLogger(), clock.NewSystemCock())
	require.NoError(t, err)
	registered := make([]string, 0, len(di.Config.IndexedItems))
	for name := range di.Config.IndexedItems {
		registered = append(registered, name)
	}
	catalogued := make([]string, 0, len(config.Widgets()))
	for _, widget := range config.Widgets() {
		catalogued = append(catalogued, widget.Name)
	}
	require.ElementsMatch(t, registered, catalogued)
}
