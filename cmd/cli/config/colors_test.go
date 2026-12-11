package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func readColorConfig(t *testing.T, content string) (*config.Cfg, error) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CONFIG_DIR", dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0600))
	return config.ReadYaml()
}

func TestUnitColorOverrides(t *testing.T) {
	t.Run("omitted colors retain defaults", func(t *testing.T) {
		cfg, err := readColorConfig(t, "left: [aerospace]\n")
		require.NoError(t, err)
		require.Equal(t, settings.Defaults(), cfg.Colors.Apply(settings.Defaults()))
	})

	t.Run("partial override retains other colors", func(t *testing.T) {
		cfg, err := readColorConfig(t, "colors:\n  border: \"0xff494d64\"\n")
		require.NoError(t, err)
		defaults := settings.Defaults()
		got := cfg.Colors.Apply(defaults)
		require.Equal(t, "0xff494d64", got.ItemBorderColor)
		require.Equal(t, "0xff494d64", got.Aerospace.WorkspaceBorderColor)
		require.Equal(t, "0xff494d64", got.Aerospace.WorkspaceFocusedBorderColor)
		require.Equal(t, defaults.IconColor, got.IconColor)
		require.Equal(t, defaults.LabelColor, got.LabelColor)
		require.Equal(t, defaults.Aerospace.WorkspaceColor, got.Aerospace.WorkspaceColor)
		require.Equal(t, defaults.Aerospace.WindowFocusedColor, got.Aerospace.WindowFocusedColor)
	})

	t.Run("dark background retains original palette", func(t *testing.T) {
		cfg, err := readColorConfig(t, "colors:\n  background: \"0xff1e1e2e\"\n")
		require.NoError(t, err)
		expected := settings.Defaults()
		expected.BarBackgroundColor = "0xff1e1e2e"
		require.Equal(t, expected, cfg.Colors.Apply(settings.Defaults()))
	})

	t.Run("foreground overrides preserve backgrounds", func(t *testing.T) {
		cfg, err := readColorConfig(t, `colors:
  foreground: "0xff1e1e2e"
  muted_foreground: "0xff3c3e4f"
  focused_foreground: "0xff181926"
`)
		require.NoError(t, err)
		defaults := settings.Defaults()
		got := cfg.Colors.Apply(defaults)
		require.Equal(t, "0xff1e1e2e", got.IconColor)
		require.Equal(t, "0xff1e1e2e", got.LabelColor)
		require.Equal(t, "0xff3c3e4f", got.Aerospace.WorkspaceColor)
		require.Equal(t, "0xff3c3e4f", got.Aerospace.WindowColor)
		require.Equal(t, "0xff181926", got.Aerospace.WorkspaceFocusedColor)
		require.Equal(t, "0xff181926", got.Aerospace.WindowFocusedColor)
		require.Equal(t, defaults.BarBackgroundColor, got.BarBackgroundColor)
		require.Equal(t, defaults.ItemBackgroundColor, got.ItemBackgroundColor)
		require.Equal(t, defaults.Aerospace.WorkspaceBackgroundColor, got.Aerospace.WorkspaceBackgroundColor)
		require.Equal(t, defaults.Aerospace.WorkspaceFocusedBackgroundColor, got.Aerospace.WorkspaceFocusedBackgroundColor)
	})

	t.Run("unfocused workspace background preserves focused fill and bar", func(t *testing.T) {
		cfg, err := readColorConfig(t, "colors:\n  unfocused_workspace_background: \"0xff313244\"\n")
		require.NoError(t, err)
		expected := settings.Defaults()
		expected.Aerospace.WorkspaceBackgroundColor = "0xff313244"
		require.Equal(t, expected, cfg.Colors.Apply(settings.Defaults()))
	})
}

func TestUnitInvalidColorOverrides(t *testing.T) {
	for _, key := range []string{
		"background", "unfocused_workspace_background", "border", "foreground", "muted_foreground", "focused_foreground",
	} {
		t.Run(key, func(t *testing.T) {
			for _, value := range []string{"", "red", "#494d64", "0xffxyz123", "0xff123", "0x100000000"} {
				_, err := readColorConfig(t, "colors:\n  "+key+": \""+value+"\"\n")
				require.ErrorContains(t, err, "colors."+key)
			}
		})
	}
}

func TestUnitAerospaceHelpConfig(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		enabled    bool
	}{
		{"default", "left: [aerospace]\n", true},
		{"enabled", "aerospace:\n  help: true\n", true},
		{"disabled", "aerospace:\n  help: false\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := readColorConfig(t, tc.yaml)
			require.NoError(t, err)
			require.Equal(t, tc.enabled, cfg.Aerospace.HelpEnabled())
		})
	}
}
