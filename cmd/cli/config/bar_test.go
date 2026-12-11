package config_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/stretchr/testify/require"
)

type topmostBar struct {
	sketchybar.API
	commands []string
}

func (bar *topmostBar) Run(_ context.Context, args []string) error {
	bar.commands = append(bar.commands, args...)
	return nil
}

func TestUnitBarTopmostConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		want       sketchybar.Topmost
	}{
		{"omitted", "left: []\n", sketchybar.TopmostOff},
		{"empty bar", "bar: {}\n", sketchybar.TopmostOff},
		{"off", "bar: {topmost: \"off\"}\n", sketchybar.TopmostOff},
		{"on", "bar: {topmost: \"on\"}\n", sketchybar.TopmostOn},
		{"window", "bar: {topmost: window}\n", sketchybar.TopmostWindow},
		{"unquoted off", "bar: {topmost: off}\n", sketchybar.TopmostOff},
		{"unquoted on", "bar: {topmost: on}\n", sketchybar.TopmostOn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CONFIG_DIR", dir)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(tc.yaml), 0600))
			cfg, err := config.ReadYaml()
			require.NoError(t, err)
			require.Equal(t, tc.want, cfg.Bar.TopmostMode())
			bar := &topmostBar{}
			initializer := config.NewConfig(cfg, nil, bar, nil, items.WentsketchyItems{})
			require.NoError(t, initializer.Init(t.Context()))
			require.Contains(t, bar.commands, "topmost="+string(tc.want))
		})
	}
}

func TestUnitInvalidBarTopmostConfiguration(t *testing.T) {
	for _, value := range []string{"\"\"", "always", "toggle", "true", "false", "1", "0", "[]", "{}"} {
		t.Run(value, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CONFIG_DIR", dir)
			content := "bar: {topmost: " + value + "}\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0600))
			_, err := config.ReadYaml()
			require.Error(t, err)
			if value != "[]" && value != "{}" {
				require.ErrorContains(t, err, "bar.topmost")
			}
		})
	}
}
