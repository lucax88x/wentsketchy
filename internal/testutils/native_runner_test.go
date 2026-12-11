package testutils_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnitNativeRunnerRefusesLegacyOptIn(t *testing.T) {
	dir := t.TempDir()
	// No installed executable is on PATH: even the build must not start.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\nexit 99\n"), 0700))
	command := exec.CommandContext(t.Context(), "/bin/sh", "../../scripts/test-native.sh")
	command.Env = []string{"PATH=" + dir, "WENTSKETCHY_INTEGRATION=1"}
	out, err := command.CombinedOutput()
	require.Error(t, err)
	require.Equal(t, 1, command.ProcessState.ExitCode())
	require.Contains(t, string(out), "dedicated macOS session")
}
