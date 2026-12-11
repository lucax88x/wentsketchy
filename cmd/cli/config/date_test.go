package config_test

import (
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/clock"
	"github.com/stretchr/testify/require"
)

func TestUnitDateWidgetLegacyConfig(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		want       config.Cfg
	}{
		{"clock only", "right: [calendar]\n", config.Cfg{Right: []string{"date"}}},
		{"date only", "right: [date]\n", config.Cfg{Right: []string{"date"}}},
		{"date then clock", "right: [wifi, date, cpu, calendar, battery]\n",
			config.Cfg{Right: []string{"wifi", "date", "cpu", "battery"}}},
		{"clock then date", "right: [wifi, calendar, cpu, date, battery]\n",
			config.Cfg{Right: []string{"wifi", "date", "cpu", "battery"}}},
		{"repeated names", "center: [calendar, date, calendar, date]\n", config.Cfg{Center: []string{"date"}}},
		{"left wins", "left: [calendar]\nleft_notch: [date]\ncenter: [calendar]\nright: [date]\nright_notch: [calendar]\n",
			config.Cfg{Left: []string{"date"}, LeftNotch: []string{}, Center: []string{}, Right: []string{}, RightNotch: []string{}}},
		{"left notch wins over center", "center: [date]\nleft_notch: [calendar]\n",
			config.Cfg{LeftNotch: []string{"date"}, Center: []string{}}},
		{"center wins over right", "right: [calendar]\ncenter: [date]\n",
			config.Cfg{Center: []string{"date"}, Right: []string{}}},
		{"right wins over right notch", "right_notch: [date]\nright: [calendar]\n",
			config.Cfg{Right: []string{"date"}, RightNotch: []string{}}},
		{"right notch only", "right_notch: [calendar]\n", config.Cfg{RightNotch: []string{"date"}}},
		{"absent", "right: [wifi]\n", config.Cfg{Right: []string{"wifi"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := readColorConfig(t, tc.yaml)
			require.NoError(t, err)
			require.Equal(t, tc.want, *cfg)
			require.Equal(t, tc.name != "absent", cfg.Enabled("date"))
		})
	}
}

func TestUnitDateWidgetLegacyConfigInitializesOnce(t *testing.T) {
	cfg, err := readColorConfig(t, "right: [calendar, date]\n")
	require.NoError(t, err)
	bar := &sessionInitBar{}
	date := items.NewDateItem(clock.NewSystemCock())
	configured := config.NewConfig(cfg, nil, bar, items.IndexedWentsketchyItems{"date": date}, items.WentsketchyItems{Date: date})
	require.NoError(t, configured.Init(t.Context()))
	count := 0
	for i := 0; i+3 < len(bar.calls[0]); i++ {
		if bar.calls[0][i] == "--add" && bar.calls[0][i+1] == "item" && bar.calls[0][i+2] == "date" {
			count++
		}
	}
	require.Equal(t, 1, count)
	require.NotContains(t, bar.calls[0], "calendar")
}
