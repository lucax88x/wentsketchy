//nolint:testpackage // Inspect diagnostics from an isolated executable, without native services.
package commands

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnitSubscriberDiagnosticsIncludeEventsStderrAndReaping(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' 'invalid-json' '{}' '{"_event":"focus-changed","windowId":42}'
printf '%s\n' 'server disconnected' >&2
exit 7
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aerospace"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	stream := make(chan barEvent, 8)
	healthy, err := subscribeOnce(t.Context(), logger, stream)
	require.True(t, healthy)
	require.ErrorContains(t, err, "server disconnected")
	require.Len(t, stream, 2)
	seen := map[string][]map[string]any{}
	for line := range strings.SplitSeq(strings.TrimSpace(logs.String()), "\n") {
		var record map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &record))
		message, ok := record["msg"].(string)
		require.True(t, ok)
		seen[message] = append(seen[message], record)
	}
	require.Len(t, seen["subscriber started"], 1)
	require.Len(t, seen["malformed subscriber event"], 2)
	require.Len(t, seen["subscriber event"], 1)
	require.Len(t, seen["subscriber reaped"], 1)
	reaped := seen["subscriber reaped"][0]
	require.EqualValues(t, 1, reaped["event_count"])
	require.EqualValues(t, 7, reaped["exit_code"])
	require.Equal(t, "server disconnected\n", reaped["stderr"])
	require.Equal(t, seen["subscriber started"][0]["child_pid"], reaped["child_pid"])
}
