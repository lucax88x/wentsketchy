//go:build darwin || linux

//nolint:testpackage // Verify the read-only process-lock guard with a fake lock holder.
package testutils

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUnitNativeLockHelper(t *testing.T) {
	path := os.Getenv("WENTSKETCHY_FAKE_LOCK")
	if path == "" {
		t.Skip("fake lock subprocess helper")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	require.NoError(t, err)
	defer file.Close()
	lock := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0}
	require.NoError(t, syscall.FcntlFlock(file.Fd(), syscall.F_SETLK, &lock))
	require.NoError(t, os.WriteFile(path+".ready", []byte("ready"), 0600))
	_, err = io.Copy(io.Discard, os.Stdin)
	require.NoError(t, err)
}

func TestUnitNativeLockRejectsRunningBar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fake-default-bar.lock")
	require.NoError(t, checkNativeBarLock(path))
	executable, err := os.Executable()
	require.NoError(t, err)
	command := exec.CommandContext(t.Context(), executable, "-test.run=^TestUnitNativeLockHelper$")
	command.Env = append(os.Environ(), "WENTSKETCHY_FAKE_LOCK="+path)
	stdin, err := command.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, command.Start())
	t.Cleanup(func() { _ = stdin.Close(); _ = command.Process.Kill(); _ = command.Wait() })
	require.Eventually(t, func() bool { _, err := os.Stat(path + ".ready"); return err == nil },
		3*time.Second, 10*time.Millisecond)
	require.ErrorContains(t, checkNativeBarLock(path), "lock is held")
	require.NoError(t, stdin.Close())
	require.NoError(t, command.Wait())
	require.NoError(t, checkNativeBarLock(path), "a stale, unlocked file does not indicate a live bar")
}
