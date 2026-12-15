package items_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/stretchr/testify/require"
)

func TestUnitMenuScopeResolvesSymlinks(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "sketchybar")
	require.NoError(t, os.Symlink(target, link))
	t.Setenv("BAR_NAME", "")

	t.Setenv("CONFIG_DIR", target)
	direct := items.MenuScope(nil)
	t.Setenv("CONFIG_DIR", link)
	require.Equal(t, direct, items.MenuScope(nil), "a symlinked config dir must reach the same helper")
}
