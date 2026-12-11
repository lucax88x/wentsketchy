//nolint:testpackage // Verify the shared writer and handler using temporary files.
package logging

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func records(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	var result []map[string]any
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		var record map[string]any
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &record))
		result = append(result, record)
	}
	require.NoError(t, scanner.Err())
	return result
}

func TestUnitConsoleTextAndJSONFile(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var console bytes.Buffer
	var level slog.LevelVar
	path := filepath.Join(t.TempDir(), "logs", "wentsketchy.jsonl")
	logger := New(&console, &level, path)
	widget := logger.With("component", "sensors")
	SetInvocation(logger, "update", slog.String("widget", "sensors.fans"), slog.String("event", "routine"))
	widget.DebugContext(t.Context(), "measurement completed", "duration_ms", 12.5)
	widget.WarnContext(t.Context(), "reading unavailable", "raw_value", -1)
	level.Set(slog.LevelDebug)
	widget.DebugContext(t.Context(), "debug enabled")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	disk := records(t, data)
	require.Len(t, disk, 3)
	terminal := strings.Split(strings.TrimSpace(console.String()), "\n")
	require.Len(t, terminal, 2)
	require.Contains(t, terminal[0], "WRN reading unavailable")
	require.Contains(t, terminal[0], "command=update")
	require.Contains(t, terminal[0], "widget=sensors.fans")
	require.Contains(t, terminal[0], "raw_value=-1")
	require.Contains(t, terminal[1], "DBG debug enabled")
	for _, line := range terminal {
		require.False(t, json.Valid([]byte(line)))
	}
	for _, record := range disk {
		require.Equal(t, "update", record["command"])
		require.Equal(t, "sensors.fans", record["widget"])
		require.Equal(t, "routine", record["event"])
		require.Equal(t, "sensors", record["component"])
		require.EqualValues(t, os.Getpid(), record["pid"])
		require.NotEmpty(t, record["invocation_id"])
		require.NotEmpty(t, record["time"])
	}
	require.Equal(t, disk[0]["invocation_id"], disk[2]["invocation_id"])
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestUnitLogFailureFallsBackWithoutDuplicateMessages(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var console bytes.Buffer
	parent := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(parent, nil, 0600))
	logger := New(&console, slog.LevelInfo, filepath.Join(parent, "log"))
	logger.DebugContext(t.Context(), "file only diagnostic")
	logger.WarnContext(t.Context(), "widget unavailable")
	output := strings.Split(strings.TrimSpace(console.String()), "\n")
	require.Len(t, output, 3)
	require.Contains(t, output[0], "WRN log file unavailable; using console")
	require.Contains(t, output[1], "DBG file only diagnostic")
	require.Contains(t, output[2], "WRN widget unavailable")
}

func TestUnitPanicPersistsBeforeRepanic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	var console bytes.Buffer
	logger := New(&console, slog.LevelInfo, path)
	require.PanicsWithValue(t, "worker failed", func() {
		defer Panic(t.Context(), logger.With("component", "worker"))
		panic("worker failed")
	})
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	output := records(t, data)
	require.Len(t, output, 1)
	require.Equal(t, "worker failed", output[0]["panic"])
	require.Contains(t, output[0]["stack"], "TestUnitPanicPersistsBeforeRepanic")
}

// TestIntegrationLogWriterProcess is a subprocess fixture, never a desktop service.
func TestIntegrationLogWriterProcess(t *testing.T) {
	path := os.Getenv("WENTSKETCHY_LOG_TEST_PATH")
	if path == "" {
		t.Skip("subprocess fixture")
	}
	writer := &rotatingWriter{path: path, limit: 1024, backups: 12}
	for sequence := range 20 {
		data, err := json.Marshal(map[string]any{"worker": os.Getpid(), "sequence": sequence, "padding": strings.Repeat("x", 32)})
		require.NoError(t, err)
		_, err = writer.Write(append(data, '\n'))
		require.NoError(t, err)
	}
}

func TestIntegrationConcurrentRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	executable, err := os.Executable()
	require.NoError(t, err)
	var children []*exec.Cmd
	for range 4 {
		cmd := exec.CommandContext(t.Context(), executable, "-test.run=^TestIntegrationLogWriterProcess$")
		cmd.Env = append(os.Environ(), "WENTSKETCHY_LOG_TEST_PATH="+path)
		require.NoError(t, cmd.Start())
		children = append(children, cmd)
		t.Cleanup(func() { _ = cmd.Process.Kill() })
	}
	for _, cmd := range children {
		require.NoError(t, cmd.Wait())
	}
	files, err := filepath.Glob(path + "*")
	require.NoError(t, err)
	seen := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, ".lock") {
			continue
		}
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		require.LessOrEqual(t, len(data), 1024)
		for _, record := range records(t, data) {
			key := fmt.Sprintf("%v/%v", record["worker"], record["sequence"])
			require.False(t, seen[key], "duplicate record %s", key)
			seen[key] = true
		}
	}
	require.Greater(t, len(files), 2)
	require.Len(t, seen, 80)
}

func TestUnitRotationRetentionAndCaptureBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	writer := &rotatingWriter{path: path, limit: 100, backups: 2}
	for sequence := range 40 {
		_, err := fmt.Fprintf(writer, "{\"sequence\":%d}\n", sequence)
		require.NoError(t, err)
	}
	files, err := filepath.Glob(path + ".*")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{path + ".lock", path + ".1", path + ".2"}, files)
	for index := range 3 {
		file := path
		if index > 0 {
			file += "." + strconv.Itoa(index)
		}
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		require.NotEmpty(t, records(t, data))
	}
	var capture Capture
	_, err = capture.Write([]byte(strings.Repeat("x", 10000)))
	require.NoError(t, err)
	require.Len(t, capture.data, captureLimit)
	require.Equal(t, strings.Repeat("x", captureLimit)+" [truncated]", capture.String())
	require.Equal(t, capture.String(), Excerpt(strings.Repeat("x", 10000)))
}
