//nolint:testpackage // Verify the preflight without querying any installed native executable.
package testutils

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUnitNativeSessionGuard(t *testing.T) {
	for _, test := range []struct {
		name, script string
		env          []string
		wantError    string
		queried      bool
	}{
		{"missing flag", "", nil, "dedicated macOS session", false},
		{"legacy flag", "", []string{"WENTSKETCHY_INTEGRATION=1"}, "legacy integration flag", false},
		{"default bar running", "printf '%s' '{\"items\":[]}'", []string{dedicatedSessionVariable + "=1"}, "reachable", true},
		{"default bar absent", "exit 0", []string{dedicatedSessionVariable + "=1"}, "", true},
		{"probe failed", "exit 1", []string{dedicatedSessionVariable + "=1"}, "could not establish", true},
		{"probe stuck", "exec /bin/sleep 60", []string{dedicatedSessionVariable + "=1"}, "could not establish", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "queried")
			binary := filepath.Join(dir, "sketchybar")
			script := "#!/bin/sh\n[ \"$1:$2:$BAR_NAME\" = '--query:bar:sketchybar' ] || exit 2\n" +
				"echo queried > " + shellQuote(marker) + "\n" + test.script + "\n"
			require.NoError(t, os.WriteFile(binary, []byte(script), 0700))
			env := append(append([]string(nil), test.env...), "BAR_NAME=wrong-instance", "USER=fake-test-user")
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := checkNativeSession(ctx, binary, env)
			if test.wantError == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, test.wantError)
			}
			if test.queried {
				require.FileExists(t, marker)
			} else {
				require.NoFileExists(t, marker, "a missing assertion must be rejected before running any command")
			}
		})
	}
}
