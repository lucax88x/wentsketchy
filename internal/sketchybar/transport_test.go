//nolint:testpackage // Inspect which transport is selected.
package sketchybar

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/stretchr/testify/require"
)

func environment(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestUnitEncodeMessageMatchesCLILayout(t *testing.T) {
	message, err := EncodeMessage([]string{"--set", "date", "label=12:00"})
	require.NoError(t, err)
	require.Equal(t, []byte("--set\x00date\x00label=12:00\x00\x00"), message)

	message, err = EncodeMessage([]string{"--set", "date", "label="})
	require.NoError(t, err)
	require.Equal(t, []byte("--set\x00date\x00label=\x00\x00"), message)

	_, err = EncodeMessage([]string{"--set", "da\x00te"})
	require.ErrorContains(t, err, "NUL")
}

func TestUnitReplyErrorFollowsCLIExitStatus(t *testing.T) {
	require.NoError(t, ReplyError(""))
	require.NoError(t, ReplyError(`{"items":[]}`))
	// Warnings are printed to stdout by the CLI, which still exits 0.
	require.NoError(t, ReplyError("[?] Reload: Invalid config path 'x'\n"))
	require.ErrorContains(t, ReplyError("[!] Set: Item not found 'nope'\n"), "Item not found 'nope'")
}

func TestUnitBarNameFollowsSketchyBarEnvironment(t *testing.T) {
	require.Equal(t, "sketchybar", BarName(environment(nil)))
	require.Equal(t, "bottombar", BarName(environment(map[string]string{"BAR_NAME": "bottombar"})))
	require.Equal(t, "git.felix.bottombar", ServiceName("bottombar"))
}

func TestUnitNewTransportSelection(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	runner := command.NewCommand(logger)
	machSupported := runtime.GOOS == "darwin" && cgoEnabled
	for _, tc := range []struct {
		name     string
		env      map[string]string
		wantMach bool
		wantErr  bool
	}{
		{"default", nil, machSupported, false},
		{"explicit mach", map[string]string{TransportVariable: TransportMach}, machSupported, false},
		{"explicit cli", map[string]string{TransportVariable: TransportCLI}, false, false},
		// The native fixture's wrapper must see every command.
		{"native fixture", map[string]string{nativeTestBarVariable: "/tmp/bar"}, false, false},
		{"native fixture with mach", map[string]string{TransportVariable: TransportMach, nativeTestBarVariable: "/tmp/bar"}, false, false},
		{"unknown", map[string]string{TransportVariable: "http"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport, err := NewTransport(logger, runner, environment(tc.env))
			if tc.wantErr {
				require.ErrorContains(t, err, TransportVariable)
				return
			}
			require.NoError(t, err)
			_, isCLI := transport.(cliTransport)
			require.Equal(t, !tc.wantMach, isCLI)
		})
	}
}

func TestUnitCLITransportRunsSketchyBarOnPath(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = fail ]; then echo '[!] boom' >&2; exit 1; fi\nprintf '%s|' \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sketchybar"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	transport := NewCLITransport(command.NewCommand(slog.New(slog.DiscardHandler)))

	out, err := transport.Apply(t.Context(), []string{"--set", "date", "label=a b"})
	require.NoError(t, err)
	require.Equal(t, "--set|date|label=a b|", out)
	out, err = transport.Query(t.Context(), []string{"--query", "bar"})
	require.NoError(t, err)
	require.Equal(t, "--query|bar|", out)
	_, err = transport.Apply(t.Context(), []string{"fail"})
	require.ErrorContains(t, err, "boom")
}
