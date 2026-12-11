package args_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/stretchr/testify/require"
)

func TestUnitCallbackArgumentQuoting(t *testing.T) {
	value := "a'$(false); café\nnext"
	script, err := args.BuildCommand("cpu-processes", "page", value)
	require.NoError(t, err)
	start := strings.Index(script, " 'cpu-processes'")
	require.Positive(t, start)
	out, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", "printf '%s\\n'"+script[start:]).Output()
	require.NoError(t, err)
	require.Equal(t, "cpu-processes\npage\n"+value+"\n", string(out))
}
