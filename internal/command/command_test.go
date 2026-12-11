package command_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/stretchr/testify/require"
)

func TestUnitFailureIncludesBoundedStderrAndOperation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "helper")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s' 'helper refused request' >&2\nexit 7\n"), 0700))
	var logs bytes.Buffer
	runner := command.NewCommand(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	_, err := runner.Run(t.Context(), path, "fans")
	require.ErrorContains(t, err, "helper refused request")
	require.ErrorContains(t, err, "exit status 7")
	var record map[string]any
	require.NoError(t, json.Unmarshal(logs.Bytes(), &record))
	require.Equal(t, "fans", record["operation"])
	require.EqualValues(t, 7, record["exit_code"])
	require.Equal(t, "error", record["outcome"])
	require.Contains(t, record, "duration_ms")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s' '"+strings.Repeat("x", 10000)+"' >&2\nexit 1\n"), 0700))
	_, err = runner.Run(t.Context(), path, "fans")
	require.ErrorContains(t, err, "[truncated]")
	require.Less(t, len(err.Error()), 4500)
}

func TestUnitCommandCancellationPreservesCause(t *testing.T) {
	path := filepath.Join(t.TempDir(), "helper")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0700))
	var logs bytes.Buffer
	runner := command.NewCommand(slog.New(slog.NewJSONHandler(&logs, nil)))
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := runner.Run(ctx, path, "wait")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
