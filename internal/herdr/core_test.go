package herdr_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/stretchr/testify/require"
)

func fakeCLI(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hc")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700))
	return path
}

func TestUnitCoreListAndDetails(t *testing.T) {
	core := herdr.New(fakeCLI(t, `case "$1" in
ls) printf '%s\n' '{"terminals":[
{"address":"t1","agent":"codex","state":"live","status":"working"},
{"address":"fedora/t1","agent":"codex","where":"repo / 1","state":"live","status":"blocked"},
{"address":"t2","agent":"zsh","state":"live"},{"address":"t3","state":"finished","status":"done"}]}' ;;
get) [ "$2" = --json ] && [ "$3" = -- ] && [ "$4" = fedora/t1 ] || exit 2
printf '%s\n' '{"address":"fedora/t1","state":"live","cwd":"/old",
"foreground":{"name":"codex","cwd":"/current"},
"status":{"state":"blocked","msg":"Approval?","kind":"permission","progress":35}}' ;;
esac`))
	agents, err := core.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []herdr.Agent{
		{Address: "fedora/t1", App: "codex", Where: "repo / 1", Status: "blocked"},
		{Address: "t1", App: "codex", Status: "working"},
	}, agents)
	terminal, err := core.Get(t.Context(), "fedora/t1")
	require.NoError(t, err)
	require.Equal(t, "/current", terminal.Agent().Cwd)
	require.Equal(t, "codex", terminal.Agent().App)
	require.Equal(t, "permission", terminal.Status.Kind)
	require.Equal(t, 35, *terminal.Status.Progress)
}

func TestUnitCoreBadOutputAndCancellation(t *testing.T) {
	for _, output := range []string{"not-json", "{}", `{"terminals":null}`} {
		t.Run(output, func(t *testing.T) {
			core := herdr.New(fakeCLI(t, "printf '%s' '"+output+"'"))
			_, err := core.List(t.Context())
			require.Error(t, err)
		})
	}
	core := herdr.New(filepath.Join(t.TempDir(), "missing"))
	_, err := core.List(t.Context())
	require.Error(t, err)
	core = herdr.New(fakeCLI(t, "exec sleep 60"))
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = core.List(ctx)
	require.Error(t, err)
	require.Less(t, time.Since(start), 2*time.Second)
}

func TestUnitCoreEvents(t *testing.T) {
	snapshot := `{"seq":8,"terminals":[
{"address":"t1","state":"live","status":{"app":"codex","state":"done"}},
{"address":"t2","state":"live","status":null},
{"address":"fedora/t1","state":"live","status":{"app":"custom","state":"new-state"}},
{"address":"t3","state":"finished","status":{"state":"done"}}]}`
	change, relevant, err := herdr.DecodeChange([]byte(snapshot))
	require.NoError(t, err)
	require.True(t, relevant)
	require.True(t, change.Snapshot)
	require.Equal(t, []string{"t1", "fedora/t1"}, []string{change.Agents[0].Address, change.Agents[1].Address})
	missed, relevant, err := herdr.DecodeChange([]byte(`{"method":"missed","params":` + snapshot + `}`))
	require.NoError(t, err)
	require.True(t, relevant)
	require.Equal(t, change, missed)
	for _, kind := range []string{"status", "created", "finished", "removed", "labels", "lost", "restarted", "turn"} {
		_, relevant, err = herdr.DecodeChange([]byte(`{"method":"event","params":{"type":"` + kind + `"}}`))
		require.NoError(t, err)
		require.True(t, relevant)
	}
	for _, line := range []string{
		`{"method":"heartbeat","params":{"seq":9}}`,
		`{"method":"event","params":{"type":"title"}}`,
		`{"method":"event","params":{"type":"size"}}`,
		`{"method":"event","params":{"type":"doc"}}`,
	} {
		_, relevant, err = herdr.DecodeChange([]byte(line))
		require.NoError(t, err)
		require.False(t, relevant)
	}
	_, _, err = herdr.DecodeChange([]byte("bad JSON"))
	require.Error(t, err)
}

func TestUnitCoreStatusOrder(t *testing.T) {
	states := []string{"idle", "new-state", "working", "done", "error", "blocked"}
	agents := make([]herdr.Agent, 0, len(states))
	for _, state := range states {
		agents = append(agents, herdr.Agent{Address: state, Status: state})
	}
	herdr.Sort(agents)
	labels := make([]string, 0, len(states))
	for _, agent := range agents {
		labels = append(labels, herdr.Label(agent.Status))
	}
	require.Equal(t, []string{"Waiting", "Error", "Finished", "Working", "Unknown", "Ready"}, labels)
}

func TestUnitCoreReconnectAndReap(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv("HERDR_TEST_CALLS", calls)
	core := herdr.New(fakeCLI(t, `echo $$ >> "$HERDR_TEST_CALLS"
printf '%s\n' '{"seq":1,"terminals":[]}'
if [ "$(wc -l < "$HERDR_TEST_CALLS")" -eq 1 ]; then exit 1; fi
exec sleep 60`))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changes := make(chan herdr.Change, 8)
	done := make(chan struct{})
	go func() { defer close(done); core.Watch(ctx, changes) }()
	t.Cleanup(func() { cancel(); <-done })
	for _, wantSnapshot := range []bool{true, false, true} {
		select {
		case change := <-changes:
			require.Equal(t, wantSnapshot, change.Snapshot)
			if !wantSnapshot {
				require.Error(t, change.Err)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("subscriber did not reconnect")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber did not shut down")
	}
	data, err := os.ReadFile(calls)
	require.NoError(t, err)
	pids := strings.Fields(string(data))
	require.Len(t, pids, 2)
	for _, raw := range pids {
		pid, err := strconv.Atoi(raw)
		require.NoError(t, err)
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "child %d survived", pid)
	}
}
