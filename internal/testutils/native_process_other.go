//go:build !darwin && !linux

package testutils

import (
	"errors"
	"os/exec"
)

func configureNativeProcess(_ *exec.Cmd) error {
	return errors.New("native test fixtures require Unix process groups")
}

func checkDefaultBarLock(_ []string) error {
	return errors.New("native test fixtures require Unix process locks")
}
