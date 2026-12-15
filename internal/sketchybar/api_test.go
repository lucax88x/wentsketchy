package sketchybar_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/stretchr/testify/require"
)

func TestUnitQueryBarLogsInvalidResponseLength(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s' \"$BAR_RESPONSE\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sketchybar"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	api := sketchybar.NewAPI(logger, command.NewCommand(slog.New(slog.DiscardHandler)))

	for _, response := range []string{"", " \n", `{"items":["café"`} {
		t.Setenv("BAR_RESPONSE", response)
		_, err := api.QueryBar(t.Context())
		require.ErrorContains(t, err, fmt.Sprintf("(%d bytes)", len(response)))
		var record struct {
			ResponseBytes *int `json:"response_bytes"`
		}
		require.NoError(t, json.Unmarshal(logs.Bytes(), &record))
		require.NotNil(t, record.ResponseBytes)
		require.Equal(t, len(response), *record.ResponseBytes)
		logs.Reset()
	}
	t.Setenv("BAR_RESPONSE", `{"items":["date"]}`)
	bar, err := api.QueryBar(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{"date"}, bar.Items)
	require.Empty(t, logs.String())
}
