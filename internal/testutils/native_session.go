package testutils

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const dedicatedSessionVariable = "WENTSKETCHY_DEDICATED_TEST_SESSION"
const nativeBarNameVariable = "BAR_NAME"
const defaultBarExecutable = "sketchybar"

// RequireNativeSession must run before any native fixture or live-service test.
// The flag is an operator assertion, not proof of a separate macOS login session.
func RequireNativeSession(t *testing.T) {
	t.Helper()
	if os.Getenv(dedicatedSessionVariable) != "1" {
		t.Skip("native tests require a dedicated macOS session and WENTSKETCHY_DEDICATED_TEST_SESSION=1")
	}
	binary, err := exec.LookPath(defaultBarExecutable)
	if err != nil {
		t.Fatal("native test preflight: cannot find SketchyBar:", err)
	}
	if err := checkNativeSession(t.Context(), binary, os.Environ()); err != nil {
		t.Fatal(err)
	}
}

func checkNativeSession(ctx context.Context, binary string, env []string) error {
	if environmentValue(env, dedicatedSessionVariable) != "1" {
		return errors.New("native tests require a dedicated macOS session; the legacy integration flag is insufficient")
	}
	if err := checkDefaultBarLock(env); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	// A read-only query is the only operation allowed against the default instance.
	// SketchyBar returns successful, empty output when its default service is absent.
	command := exec.CommandContext(ctx, binary, "--query", "bar")
	command.Env = replaceEnvironment(env, map[string]string{nativeBarNameVariable: defaultBarExecutable})
	command.WaitDelay = time.Second
	if err := configureNativeProcess(command); err != nil {
		return err
	}
	out, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("native test preflight could not establish that the default bar is absent: %w", err)
	}
	if len(strings.TrimSpace(string(out))) != 0 {
		return errors.New("native tests refused: the default SketchyBar instance is reachable; use a dedicated macOS session")
	}
	return nil
}

func environmentValue(env []string, name string) string {
	for index := len(env) - 1; index >= 0; index-- {
		if value, ok := strings.CutPrefix(env[index], name+"="); ok {
			return value
		}
	}
	return ""
}

func replaceEnvironment(env []string, overrides map[string]string) []string {
	result := make([]string, 0, len(env)+len(overrides))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if _, overridden := overrides[name]; !overridden {
			result = append(result, entry)
		}
	}
	for name, value := range overrides {
		result = append(result, name+"="+value)
	}
	return result
}
