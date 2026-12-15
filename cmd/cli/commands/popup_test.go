//nolint:testpackage // Exercise the shared popup command argument contract.
package commands

import (
	"testing"

	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestUnitPagedPopupArgs(t *testing.T) {
	for _, argv := range [][]string{{"toggle"}, {"close"}, {"page", "0"}, {"page", "-1"}, {"page", "999"}} {
		require.NoError(t, pagedPopupArgs(nil, argv))
	}
	for _, argv := range [][]string{nil, {"page"}, {"page", "NaN"}, {"toggle", "0"}, {"kill", "123"}, {"page", "0", "extra"}} {
		require.Error(t, pagedPopupArgs(nil, argv))
	}
}

func TestUnitCPUProcessesAcceptsNativeItems(t *testing.T) {
	cmd := NewCPUProcessesCmd(t.Context(), testutils.CreateTestLogger(), viper.New(), nil)
	require.NoError(t, cmd.Args(cmd, []string{"items"}))
	require.NoError(t, cmd.Args(cmd, []string{"page", "2"}))
	require.Error(t, cmd.Args(cmd, []string{"items", "extra"}))
	require.Error(t, cmd.Args(cmd, []string{"kill"}))
}
