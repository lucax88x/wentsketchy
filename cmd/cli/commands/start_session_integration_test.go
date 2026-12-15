//go:build darwin && nativeintegration

//nolint:testpackage // Run the real start command against an independent native SketchyBar instance.
package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

// TestIntegrationStartHelper runs in a subprocess so exit status and SIGTERM use
// the real CLI path without installing a binary or signaling the test runner.
func TestIntegrationStartHelper(t *testing.T) {
	if os.Getenv("WENTSKETCHY_START_HELPER") != "1" {
		t.Skip("subprocess helper")
	}
	require.NoError(t, testutils.ValidateNativeEnvironment(os.Environ()))
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	root := NewRootCmd(context.Background(), logger, viper.New(), &console.Console{Stdout: os.Stdout, Stderr: os.Stderr})
	root.SetArgs([]string{"start"})
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

type sessionTestProcess struct {
	cmd    *exec.Cmd
	output bytes.Buffer
	done   chan struct{}
	err    error
}

func startSessionTestProcess(t *testing.T, command string, argv []string, env []string) *sessionTestProcess {
	t.Helper()
	cmd, err := testutils.NativeProcessCommand(t.Context(), command, env, argv...)
	require.NoError(t, err)
	process := &sessionTestProcess{cmd: cmd, done: make(chan struct{})}
	process.cmd.Stdout, process.cmd.Stderr = &process.output, &process.output
	process.cmd.WaitDelay = time.Second
	require.NoError(t, process.cmd.Start())
	go func() {
		process.err = process.cmd.Wait()
		close(process.done)
	}()
	t.Cleanup(func() {
		select {
		case <-process.done:
		default:
			_ = process.cmd.Cancel()
			process.wait(t)
		}
		if t.Failed() {
			t.Logf("%s output:\n%s", command, process.output.String())
		}
	})
	return process
}

func (process *sessionTestProcess) wait(t *testing.T) {
	t.Helper()
	process.waitWithin(t, 5*time.Second)
}

func (process *sessionTestProcess) waitWithin(t *testing.T, timeout time.Duration) {
	t.Helper()
	select {
	case <-process.done:
	case <-time.After(timeout):
		t.Fatal("process failed to exit")
	}
}

type sessionTestFixture struct {
	*testutils.NativeFixture
	server *sessionTestProcess
}

func newSessionTestFixture(t *testing.T) *sessionTestFixture {
	t.Helper()
	return newSessionTestFixtureWithConfig(t, "#!/bin/sh\nexit 0\n")
}

func newSessionTestFixtureWithConfig(t *testing.T, script string) *sessionTestFixture {
	t.Helper()
	native := testutils.NewNativeFixture(t, script)
	dir := native.Dir
	hc := filepath.Join(dir, "hc")
	require.NoError(t, os.WriteFile(hc, []byte(`#!/bin/sh
if [ "$1" = events ]; then
  echo $$ >> "$SESSION_TEST_PIDS"
  printf '%s\n' '{"terminals":[]}'
  exec /bin/sleep 60
fi
printf '%s\n' '{"terminals":[]}'
`), 0700))
	quotedHC, err := json.Marshal(hc)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"),
		fmt.Appendf(nil, "left: [herdr]\nherdr:\n  command: %s\n", quotedHC), 0600))
	fixture := &sessionTestFixture{NativeFixture: native}
	helper, err := os.Executable()
	require.NoError(t, err)
	fixture.Env = append(fixture.Env, "SESSION_TEST_HELPER="+helper, "WENTSKETCHY_START_HELPER=1",
		"SESSION_TEST_PIDS="+filepath.Join(dir, "subscribers"))
	fixture.startServer(t)
	return fixture
}

func (fixture *sessionTestFixture) startServer(t *testing.T) {
	t.Helper()
	fixture.server = startSessionTestProcess(t, fixture.Executable, []string{"--config", fixture.Config}, fixture.Env)
	require.Eventually(t, func() bool { _, err := fixture.inventory(t.Context()); return err == nil },
		35*time.Second, 25*time.Millisecond)
	fixture.run(t, "--bar", "drawing=off")
}

func (fixture *sessionTestFixture) inventory(ctx context.Context) (query.Bar, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	command, err := fixture.Command(ctx, "--query", "bar")
	if err != nil {
		return query.Bar{}, err
	}
	out, err := command.Output()
	var result query.Bar
	if err == nil {
		err = json.Unmarshal(out, &result)
	}
	return result, err
}

func (fixture *sessionTestFixture) run(t *testing.T, argv ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	command, err := fixture.Command(ctx, argv...)
	require.NoError(t, err)
	out, err := command.CombinedOutput()
	require.NoError(t, err, "%s", out)
}

func (fixture *sessionTestFixture) startCLI(t *testing.T) *sessionTestProcess {
	t.Helper()
	executable, err := os.Executable()
	require.NoError(t, err)
	return startSessionTestProcess(t, executable, []string{"-test.run=^TestIntegrationStartHelper$"}, fixture.Env)
}

func (fixture *sessionTestFixture) subscriberPIDs() []int {
	data, _ := os.ReadFile(filepath.Join(fixture.Dir, "subscribers"))
	var pids []int
	for _, field := range strings.Fields(string(data)) {
		pid, _ := strconv.Atoi(field)
		pids = append(pids, pid)
	}
	return pids
}

func TestIntegrationStartSessionLifecycle(t *testing.T) {
	testutils.RequireNativeSession(t)
	for _, scenario := range []string{"reload", "restart", "stop", "remove marker", "SIGTERM"} {
		t.Run(scenario, func(t *testing.T) {
			fixture := newSessionTestFixture(t)
			process := fixture.startCLI(t)
			require.Eventually(t, func() bool { return len(fixture.subscriberPIDs()) == 1 },
				8*time.Second, 25*time.Millisecond)
			pid := fixture.subscriberPIDs()[0]
			t.Cleanup(func() {
				select {
				case <-process.done:
				default:
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
			inventory, err := fixture.inventory(t.Context())
			require.NoError(t, err)
			markerIndex := slices.IndexFunc(inventory.Items, func(name string) bool {
				return strings.HasPrefix(name, "wentsketchy.session.")
			})
			require.NotEqual(t, -1, markerIndex)

			duplicate := fixture.startCLI(t)
			duplicate.wait(t)
			require.Error(t, duplicate.err)
			require.Equal(t, 1, duplicate.cmd.ProcessState.ExitCode())
			require.Contains(t, duplicate.output.String(), fmt.Sprintf("PID %d", process.cmd.Process.Pid))
			require.Contains(t, duplicate.output.String(), "startup aborted")
			require.Len(t, fixture.subscriberPIDs(), 1)

			switch scenario {
			case "reload":
				fixture.run(t, "--reload")
			case "restart", "stop":
				require.NoError(t, fixture.server.cmd.Process.Signal(syscall.SIGTERM))
				fixture.server.wait(t)
				if scenario == "restart" {
					fixture.startServer(t)
				}
			case "remove marker":
				fixture.run(t, "--remove", inventory.Items[markerIndex])
			case "SIGTERM":
				require.NoError(t, process.cmd.Process.Signal(syscall.SIGTERM))
			}
			if scenario == "stop" {
				process.waitWithin(t, 2*sessionRecoveryTimeout+sessionRecoveryPause+10*time.Second)
			} else {
				process.wait(t)
			}
			if scenario == "SIGTERM" {
				require.NoError(t, process.err)
			} else {
				require.Error(t, process.err)
				require.Equal(t, 1, process.cmd.ProcessState.ExitCode())
				require.Contains(t, process.output.String(), sessionEndedMessage)
			}
			require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
			require.NotContains(t, process.output.String(), "Item not found")
			if scenario == "stop" {
				fixture.startServer(t)
			}
			// A replacement must acquire the old lock and own exactly one new subscriber.
			replacement := fixture.startCLI(t)
			require.Eventually(t, func() bool { return len(fixture.subscriberPIDs()) == 2 },
				8*time.Second, 25*time.Millisecond)
			require.NoError(t, replacement.cmd.Process.Signal(syscall.SIGTERM))
			replacement.wait(t)
			require.NoError(t, replacement.err)
			require.ErrorIs(t, syscall.Kill(fixture.subscriberPIDs()[1], 0), syscall.ESRCH)
			require.NoError(t, fixture.server.cmd.Process.Signal(syscall.SIGTERM))
			fixture.server.wait(t)
			require.NotContains(t, fixture.server.output.String(), "Item not found")
		})
	}
}

func TestIntegrationCPUOnlyPopupWatcherLifecycle(t *testing.T) {
	testutils.RequireNativeSession(t)
	fixture := newSessionTestFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(fixture.Dir, "config.yaml"), []byte("right: [cpu]\n"), 0600))
	process := fixture.startCLI(t)
	scope := fixture.PopupWatchScope()
	require.Eventually(t, func() bool { return popupwatch.Available(scope) }, 8*time.Second, 25*time.Millisecond)
	select {
	case <-process.done:
		t.Fatal("CPU-only start exited before popup dismissal could run")
	default:
	}
	require.Empty(t, fixture.subscriberPIDs())
	require.NoError(t, process.cmd.Process.Signal(syscall.SIGTERM))
	process.wait(t)
	require.NoError(t, process.err)
	require.NoFileExists(t, popupwatch.SocketPath(scope))
}

func TestIntegrationStartFromSketchybarrc(t *testing.T) {
	testutils.RequireNativeSession(t)
	// Real SketchyBar invokes the persistent command as its configuration script.
	// Unlike starting it after an empty config, this delays native query responses.
	script := "#!/bin/sh\necho $$ > \"$CONFIG_DIR/start-pid\"\nexec \"$SESSION_TEST_HELPER\" -test.run=^TestIntegrationStartHelper$\n"
	fixture := newSessionTestFixtureWithConfig(t, script)
	var owner int
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(filepath.Join(fixture.Dir, "start-pid"))
		owner, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return owner > 0
	}, 3*time.Second, 25*time.Millisecond)
	t.Cleanup(func() { _ = syscall.Kill(owner, syscall.SIGTERM) })
	require.Eventually(t, func() bool { return len(fixture.subscriberPIDs()) == 1 },
		35*time.Second, 100*time.Millisecond)
	pid := fixture.subscriberPIDs()[0]
	require.NoError(t, syscall.Kill(owner, 0))
	require.NoError(t, syscall.Kill(pid, 0))
	inventory, err := fixture.inventory(t.Context())
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(inventory.Items, func(name string) bool {
		return strings.HasPrefix(name, "wentsketchy.session.")
	}))
	// Verify the subscribers survive runtime checks once native startup finishes.
	require.Never(t, func() bool { return syscall.Kill(owner, 0) != nil || syscall.Kill(pid, 0) != nil },
		2*time.Second, 50*time.Millisecond)
	marker := inventory.Items[slices.IndexFunc(inventory.Items, func(name string) bool {
		return strings.HasPrefix(name, "wentsketchy.session.")
	})]
	fixture.run(t, "--remove", marker)
	require.Eventually(t, func() bool {
		return syscall.Kill(owner, 0) == syscall.ESRCH && syscall.Kill(pid, 0) == syscall.ESRCH
	}, 5*time.Second, 25*time.Millisecond)
	require.NoError(t, fixture.server.cmd.Process.Signal(syscall.SIGTERM))
	fixture.server.wait(t)
	require.Contains(t, fixture.server.output.String(), sessionEndedMessage)
	require.NotContains(t, fixture.server.output.String(), "Item not found")
}
