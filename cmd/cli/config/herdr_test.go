package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/stretchr/testify/require"
)

func TestUnitHerdrConfiguration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CONFIG_DIR", dir)
	for _, text := range []string{
		"left: [herdr]\n",
		"center: [herdr]\nherdr: {max_visible: 0}\n",
		"right: [herdr]\nherdr: {command: /opt/bin/hc, max_visible: 3}\n",
		"left_notch: [herdr]\n", "right_notch: [herdr]\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(text), 0600))
		cfg, err := config.ReadYaml()
		require.NoError(t, err)
		require.True(t, cfg.Enabled("herdr"))
		require.False(t, cfg.Enabled("aerospace"))
		if cfg.Herdr.Command != "" {
			require.Equal(t, 3, cfg.Herdr.VisibleLimit())
		} else {
			require.Equal(t, 6, cfg.Herdr.VisibleLimit())
		}
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("herdr: {max_visible: -1}"), 0600))
	_, err := config.ReadYaml()
	require.Error(t, err)
}
