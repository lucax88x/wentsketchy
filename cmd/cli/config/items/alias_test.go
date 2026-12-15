//nolint:testpackage // Exercise emitted batches.
package items

import (
	"testing"

	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/stretchr/testify/require"
)

func TestUnitAliasItemAddsNativeMirror(t *testing.T) {
	item, err := NewAliasItem("GlobalProtect")
	require.NoError(t, err)

	batches, err := item.Init(t.Context(), sketchybar.PositionRight, Batches{})
	require.NoError(t, err)
	require.Equal(t, []string{"--add", "alias", "GlobalProtect", "right"}, batches[0])
	require.Equal(t, []string{"--set", "GlobalProtect"}, batches[1][:2])

	updated, err := item.Update(t.Context(), batches, sketchybar.PositionRight, nil)
	require.NoError(t, err)
	require.Equal(t, batches, updated)
}

func TestUnitAliasItemRejectsEmptyMenuItem(t *testing.T) {
	_, err := NewAliasItem("  ")
	require.Error(t, err)
}
