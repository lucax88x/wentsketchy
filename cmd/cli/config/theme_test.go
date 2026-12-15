package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func TestUnitThemeResolution(t *testing.T) {
	cfg, err := readColorConfig(t, "left: [main_icon]\n")
	require.NoError(t, err)
	require.Equal(t, settings.DefaultTheme, cfg.ActiveTheme().Name)
	require.Equal(t, settings.Defaults(), cfg.Settings())

	cfg, err = readColorConfig(t, "theme: nord\n")
	require.NoError(t, err)
	require.Equal(t, "nord", cfg.ActiveTheme().Name)
	require.Equal(t, "0xff2e3440", cfg.Settings().BarBackgroundColor)

	// The menu selection takes precedence over config.yaml and survives restarts.
	require.NoError(t, config.SaveSelectedTheme("dracula"))
	require.Equal(t, "dracula", config.SelectedTheme())
	require.Equal(t, "dracula", cfg.ActiveTheme().Name)
	require.Equal(t, "dracula", cfg.Settings().Theme)

	// An unknown recorded name falls back to config.yaml.
	dir := os.Getenv("CONFIG_DIR")
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".wentsketchy-theme"), []byte("removed\n"), 0600))
	require.Empty(t, config.SelectedTheme())
	require.Equal(t, "nord", cfg.ActiveTheme().Name)

	require.ErrorContains(t, config.SaveSelectedTheme("missing"), "unknown theme")
}

func TestUnitThemeOverridesApplyOnTop(t *testing.T) {
	cfg, err := readColorConfig(t, "theme: gruvbox\ncolors:\n  background: \"0xff000000\"\nborder:\n  radius: 0\n")
	require.NoError(t, err)
	resolved := cfg.Settings()
	require.Equal(t, "gruvbox", resolved.Theme)
	require.Equal(t, "0xff000000", resolved.BarBackgroundColor)
	require.Equal(t, 0, *resolved.ItemRadius)
	require.Equal(t, "0xffebdbb2", resolved.LabelColor)
}

func TestUnitInvalidTheme(t *testing.T) {
	_, err := readColorConfig(t, "theme: neon\n")
	require.ErrorContains(t, err, "config: theme must be one of")
}

func TestUnitMenuThemeIgnoresConfiguredOverrides(t *testing.T) {
	cfg, err := readColorConfig(t, "colors:\n  background: \"0xff000000\"\n  unfocused_workspace_background: \"0xff111111\"\n")
	require.NoError(t, err)
	require.Equal(t, "0xff000000", cfg.Settings().BarBackgroundColor, "overrides tune the configured theme")

	require.NoError(t, config.SaveSelectedTheme("gruvbox"))
	resolved := cfg.Settings()
	require.Equal(t, "0xff282828", resolved.BarBackgroundColor)
	require.Equal(t, "0xff3c3836", resolved.Aerospace.WorkspaceBackgroundColor)
	require.Equal(t, resolved.SurfaceColor, resolved.Aerospace.WorkspaceBackgroundColor)

	// Picking the configured theme again restores its overrides.
	require.NoError(t, config.SaveSelectedTheme(settings.DefaultTheme))
	require.Equal(t, "0xff000000", cfg.Settings().BarBackgroundColor)
}

func TestUnitStyleResolution(t *testing.T) {
	cfg, err := readColorConfig(t, "style: underline\nborder:\n  width: 3\n")
	require.NoError(t, err)
	require.Equal(t, "underline", cfg.ActiveStyle().Name)
	require.Equal(t, 3, *cfg.Settings().ItemBorderWidth, "overrides tune the configured style")

	require.NoError(t, config.SaveSelectedStyle("blocks"))
	require.Equal(t, "blocks", cfg.Settings().Style.Name)
	require.Equal(t, 1, *cfg.Settings().ItemBorderWidth, "a menu-picked style is shown as designed")
	require.ErrorContains(t, config.SaveSelectedStyle("missing"), "unknown style")

	_, err = readColorConfig(t, "style: wavy\n")
	require.ErrorContains(t, err, "config: style must be one of")
}
