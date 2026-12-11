package icons_test

import (
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/icons"
	"github.com/stretchr/testify/require"
)

func TestUnitAppIcons(t *testing.T) {
	for _, tc := range []struct {
		app  string
		icon string
	}{
		{"Herdr", ":herdr:"},
		{"herdr", ":herdr:"},
		{"Google Chrome", ":google_chrome:"},
		{"Finder", ":finder:"},
		{"终端", ":terminal:"},
		{"Adobe Photoshop 2027", ":photoshop:"},
		{"MongoDB Compass Community", ":mongodb:"},
		{"CleanMyMac X", ":cleanmymac:"},
		{"Unmapped app for icon test", ""},
	} {
		t.Run(tc.app, func(t *testing.T) {
			icon, found := icons.LookupApp(tc.app)
			require.Equal(t, tc.icon, icon)
			require.Equal(t, tc.icon != "", found)
		})
	}
}

func TestUnitAppExactMatchBeforePrefix(t *testing.T) {
	const app = "Adobe Photoshop exact test"
	original, existed := icons.App[app]
	icons.App[app] = ":finder:"
	t.Cleanup(func() {
		if existed {
			icons.App[app] = original
		} else {
			delete(icons.App, app)
		}
	})
	icon, found := icons.LookupApp(app)
	require.True(t, found)
	require.Equal(t, ":finder:", icon)
}
