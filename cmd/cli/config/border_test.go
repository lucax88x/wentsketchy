package config_test

import (
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func TestUnitBorderOverrides(t *testing.T) {
	for _, tc := range []struct {
		name, yaml    string
		width, radius int
	}{
		{"omitted", "left: [calendar]\n", 1, 9},
		{"empty", "border: {}\n", 1, 9},
		{"null", "border:\n  width: null\n  radius: null\n", 1, 9},
		{"width only", "border:\n  width: 3\n", 3, 9},
		{"radius only", "border:\n  radius: 12\n", 1, 12},
		{"both", "border:\n  width: 2\n  radius: 45\n", 2, 45},
		{"zero", "border:\n  width: 0\n  radius: 0\n", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := readColorConfig(t, tc.yaml)
			require.NoError(t, err)
			defaults := settings.Defaults()
			got := cfg.Border.Apply(defaults)
			require.Equal(t, tc.width, *got.ItemBorderWidth)
			require.Equal(t, tc.radius, *got.ItemRadius)
			require.Equal(t, 1, *defaults.ItemBorderWidth, "overrides must not mutate defaults")
			require.Equal(t, 9, *defaults.ItemRadius)
			got.ItemBorderWidth, got.ItemRadius = defaults.ItemBorderWidth, defaults.ItemRadius
			require.Equal(t, defaults, got, "other settings must be preserved")
		})
	}
}

func TestUnitInvalidBorderOverrides(t *testing.T) {
	for _, field := range []string{"width", "radius"} {
		t.Run(field, func(t *testing.T) {
			_, err := readColorConfig(t, "border:\n  "+field+": -1\n")
			require.ErrorContains(t, err, "border."+field)
			for _, value := range []string{"wide", "true", "[]", "{}", "1.5", "1.0", "\"2\"", "9223372036854775808"} {
				_, err = readColorConfig(t, "border:\n  "+field+": "+value+"\n")
				require.ErrorContains(t, err, "border."+field, value)
			}
		})
	}
}
