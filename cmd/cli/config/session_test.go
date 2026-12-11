package config_test

import (
	"context"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/stretchr/testify/require"
)

type sessionInitBar struct {
	sketchybar.API
	calls [][]string
}

func (bar *sessionInitBar) Run(_ context.Context, argv []string) error {
	bar.calls = append(bar.calls, argv)
	return nil
}

func TestUnitSessionMarkerInitializedWithWidgets(t *testing.T) {
	for _, marker := range []string{"", "wentsketchy.session.test"} {
		t.Run(marker, func(t *testing.T) {
			bar := &sessionInitBar{}
			widget := items.NewHerdrItem(nil, bar, 6)
			cfg := config.NewConfig(&config.Cfg{Left: []string{"herdr"}}, nil, bar,
				items.IndexedWentsketchyItems{"herdr": widget}, items.WentsketchyItems{Herdr: widget})
			if marker == "" {
				require.NoError(t, cfg.Init(t.Context()))
			} else {
				require.NoError(t, cfg.InitSession(t.Context(), marker))
			}
			require.Len(t, bar.calls, 3)
			require.Contains(t, bar.calls[0], "herdr")
			if marker == "" {
				require.NotContains(t, bar.calls[0], "wentsketchy.session.test")
			} else {
				want := []string{"--add", "item", marker, "left", "--set", marker,
					"drawing=off", "width=0", "updates=off", "script=", "click_script="}
				require.Equal(t, want, bar.calls[0][len(bar.calls[0])-len(want):])
			}
			require.Equal(t, []string{"--update"}, bar.calls[2])
		})
	}
}
