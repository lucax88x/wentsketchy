package aerospace_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/aerospace"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitLoadedBindings(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join(dir, "bindings.json")
	script := "#!/bin/sh\n[ \"$*\" = 'config --get mode --json' ] || exit 1\n" +
		"/bin/cat \"$BINDINGS_FIXTURE\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	t.Setenv("BINDINGS_FIXTURE", fixture)
	logger := testutils.CreateTestLogger()
	api := aerospace.NewAPI(logger, command.NewCommand(logger))
	for _, tc := range []struct {
		name, json string
		want       []aerospace.Binding
		invalid    bool
	}{
		{name: "all modes and complete commands", json: `{
   "service":{"binding":{"esc":"reload-config; mode main"}},
   "main":{"binding":{"alt-z":"exec-and-forget echo 'hello world'","alt-a":"focus left"}},
   "other":{"binding":{"q":"close"}}
  }`, want: []aerospace.Binding{
			{Mode: "main", Shortcut: "alt-a", Command: "focus left"},
			{Mode: "main", Shortcut: "alt-z", Command: "exec-and-forget echo 'hello world'"},
			{Mode: "other", Shortcut: "q", Command: "close"},
			{Mode: "service", Shortcut: "esc", Command: "reload-config; mode main"},
		}},
		{name: "empty", json: `{"main":{"binding":{}}}`, want: []aerospace.Binding{}},
		{name: "bad JSON", json: `{`, invalid: true},
		{name: "bad binding type", json: `{"main":{"binding":{"q":42}}}`, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(fixture, []byte(tc.json), 0600))
			got, err := api.Bindings(t.Context())
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := api.Bindings(ctx)
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0700))
	ctx, cancel = context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err = api.Bindings(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
