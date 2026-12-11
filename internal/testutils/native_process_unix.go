//go:build darwin || linux

package testutils

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func configureNativeProcess(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return nil
}

func checkDefaultBarLock(env []string) error {
	user := environmentValue(env, "USER")
	if user == "" || filepath.Base(user) != user {
		return errors.New("native test preflight cannot identify the default SketchyBar lock owner")
	}
	// SketchyBar keeps a POSIX write lock here. Checking it is read-only and
	// detects a running default bar even while its CLI returns an empty response.
	return checkNativeBarLock(filepath.Join("/tmp", "sketchybar_"+user+".lock"))
}

func checkNativeBarLock(path string) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	lock := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0}
	if err := syscall.FcntlFlock(file.Fd(), syscall.F_GETLK, &lock); err != nil {
		return err
	}
	if lock.Type != syscall.F_UNLCK {
		return errors.New("native tests refused: the default SketchyBar lock is held; use a dedicated macOS session")
	}
	return nil
}
