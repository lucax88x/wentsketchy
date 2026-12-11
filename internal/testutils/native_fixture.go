package testutils

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const nativeBarVariable = "WENTSKETCHY_TEST_BAR"
const nativeTokenVariable = "WENTSKETCHY_TEST_TOKEN"

// NativeFixture shares routing and private filesystem state with all descendants.
// It never installs a binary or changes the user's bar or configuration.
type NativeFixture struct {
	Dir, Executable, Config string
	Env                     []string
}

func (fixture *NativeFixture) PopupWatchScope() string {
	return fixture.Dir + "\x00" + filepath.Base(fixture.Executable)
}

func NewNativeFixture(t *testing.T, config string) *NativeFixture {
	t.Helper()
	RequireNativeSession(t)
	binary, err := exec.LookPath(defaultBarExecutable)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := prepareNativeFixture(t.TempDir(), binary, config, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}

func prepareNativeFixture(dir, binary, config string, env []string) (*NativeFixture, error) {
	token := rand.Text()
	fixture := &NativeFixture{Dir: dir, Executable: filepath.Join(dir, "wentsketchy-native-"+token),
		Config: filepath.Join(dir, "sketchybarrc")}
	for _, child := range []string{"bin", "home", "cache", "tmp"} {
		if err := os.MkdirAll(filepath.Join(dir, child), 0700); err != nil {
			return nil, err
		}
	}
	if err := os.Symlink(binary, fixture.Executable); err != nil {
		return nil, err
	}
	files := map[string]string{
		fixture.Config: config, filepath.Join(dir, "native-token"): token + "\n",
		filepath.Join(dir, "config.yaml"):               "{}\n",
		filepath.Join(dir, "bin", defaultBarExecutable): nativeWrapper(fixture, token),
	}
	for path, contents := range files {
		mode := os.FileMode(0600)
		if path == fixture.Config || filepath.Base(path) == defaultBarExecutable {
			mode = 0700
		}
		if err := os.WriteFile(path, []byte(contents), mode); err != nil {
			return nil, err
		}
	}
	fixture.Env = replaceEnvironment(env, map[string]string{
		nativeBarVariable: fixture.Executable, nativeTokenVariable: token,
		nativeBarNameVariable: filepath.Base(fixture.Executable), "CONFIG_DIR": dir,
		"HOME": filepath.Join(dir, "home"), "XDG_CACHE_HOME": filepath.Join(dir, "cache"),
		"TMPDIR": filepath.Join(dir, "tmp"),
		"PATH":   filepath.Join(dir, "bin") + string(os.PathListSeparator) + environmentValue(env, "PATH"),
	})
	return fixture, nil
}

func nativeWrapper(fixture *NativeFixture, token string) string {
	return "#!/bin/sh\n" +
		"if [ \"${WENTSKETCHY_TEST_BAR-}\" != " + shellQuote(fixture.Executable) + " ] ||\n" +
		"   [ \"${WENTSKETCHY_TEST_TOKEN-}\" != " + shellQuote(token) + " ] ||\n" +
		"   [ \"${CONFIG_DIR-}\" != " + shellQuote(fixture.Dir) + " ] ||\n" +
		"   [ \"${BAR_NAME-}\" != " + shellQuote(filepath.Base(fixture.Executable)) + " ]; then\n" +
		"  echo 'native test routing missing or incorrect; refusing SketchyBar command' >&2\n  exit 78\nfi\n" +
		"IFS= read -r token < " + shellQuote(filepath.Join(fixture.Dir, "native-token")) + " || exit 78\n" +
		"[ \"$token\" = " + shellQuote(token) + " ] || exit 78\n" +
		"exec " + shellQuote(fixture.Executable) + " \"$@\"\n"
}

// ValidateNativeEnvironment rejects missing routing and stale or foreign fixtures.
// Subprocess test helpers call this before constructing the real CLI.
func ValidateNativeEnvironment(env []string) error {
	if environmentValue(env, dedicatedSessionVariable) != "1" {
		return errors.New("native callback is outside a dedicated test session")
	}
	dir, binary := environmentValue(env, "CONFIG_DIR"), environmentValue(env, nativeBarVariable)
	token := environmentValue(env, nativeTokenVariable)
	if !filepath.IsAbs(dir) || token == "" || binary != filepath.Join(dir, "wentsketchy-native-"+token) ||
		environmentValue(env, nativeBarNameVariable) != filepath.Base(binary) ||
		!strings.HasPrefix(environmentValue(env, "PATH"), filepath.Join(dir, "bin")+string(os.PathListSeparator)) ||
		environmentValue(env, "HOME") != filepath.Join(dir, "home") {
		return errors.New("native callback has missing or incorrect instance routing")
	}
	stored, err := os.ReadFile(filepath.Join(dir, "native-token"))
	if err != nil || string(stored) != token+"\n" {
		return errors.New("native callback has a stale or incorrect fixture token")
	}
	return nil
}

func (fixture *NativeFixture) validate() error {
	if err := ValidateNativeEnvironment(fixture.Env); err != nil {
		return err
	}
	if environmentValue(fixture.Env, nativeBarVariable) != fixture.Executable ||
		environmentValue(fixture.Env, "CONFIG_DIR") != fixture.Dir {
		return errors.New("native fixture identity does not match its environment")
	}
	return nil
}

func (fixture *NativeFixture) Command(ctx context.Context, argv ...string) (*exec.Cmd, error) {
	if err := fixture.validate(); err != nil {
		return nil, err
	}
	return NativeProcessCommand(ctx, fixture.Executable, fixture.Env, argv...)
}

func (fixture *NativeFixture) Callback(ctx context.Context, script string, env ...string) (*exec.Cmd, error) {
	if err := fixture.validate(); err != nil {
		return nil, err
	}
	return NativeProcessCommand(ctx, "/bin/sh", append(append([]string(nil), fixture.Env...), env...), "-c", script)
}

// NativeProcessCommand validates fixture routing and kills the whole process group
// on cancellation, including server scripts and callbacks spawned by descendants.
func NativeProcessCommand(ctx context.Context, executable string, env []string, argv ...string) (*exec.Cmd, error) {
	if err := ValidateNativeEnvironment(env); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(executable) {
		return nil, errors.New("native test processes require an explicit absolute executable")
	}
	if filepath.Base(executable) == defaultBarExecutable {
		return nil, errors.New("native test processes must not target the default SketchyBar executable")
	}
	command := exec.CommandContext(ctx, executable, argv...)
	command.Env, command.WaitDelay = append([]string(nil), env...), time.Second
	if err := configureNativeProcess(command); err != nil {
		return nil, err
	}
	return command, nil
}

// CallbackScript embeds the environment for callbacks launched by SketchyBar.
// Fresh CLI processes inherit the same routing when they generate new scripts.
func (fixture *NativeFixture) CallbackScript(executable string) string {
	parts := []string{"env"}
	for _, name := range []string{nativeBarVariable, nativeTokenVariable, dedicatedSessionVariable,
		nativeBarNameVariable, "CONFIG_DIR", "HOME", "XDG_CACHE_HOME", "TMPDIR", "PATH"} {
		parts = append(parts, shellQuote(name+"="+environmentValue(fixture.Env, name)))
	}
	return strings.Join(append(parts, shellQuote(executable)), " ")
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
