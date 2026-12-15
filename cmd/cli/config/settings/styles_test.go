package settings_test

import (
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/stretchr/testify/require"
)

func TestUnitStylesAreUniqueAndDefaultKeepsDefaults(t *testing.T) {
	seen := map[string]bool{}
	for _, style := range settings.Styles() {
		require.False(t, seen[style.Name])
		seen[style.Name] = true
		require.NotEmpty(t, style.Description)
	}
	style, ok := settings.LookupStyle(" Merged ")
	require.True(t, ok)
	require.True(t, style.Lined())
	outlined, ok := settings.LookupStyle(settings.DefaultStyle)
	require.True(t, ok)
	require.Equal(t, settings.Defaults(), outlined.Apply(settings.Defaults()))
	_, ok = settings.LookupStyle("missing")
	require.False(t, ok)
}
