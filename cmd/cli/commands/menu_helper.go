package commands

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/nativemenu"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
)

// menuHelperBackoff paces restarts; a helper that dies at once waits longer.
func menuHelperBackoff(ran time.Duration) time.Duration {
	if ran < 10*time.Second {
		return 5 * time.Second
	}
	return time.Second
}

// runMenuHelper keeps the native menu helper alive for the start session.
// The helper also exits by itself when this process ends.
func runMenuHelper(ctx context.Context, di *wentsketchy.Wentsketchy) {
	logger := di.Logger.With("component", "native_menu")
	path, err := nativemenu.HelperPath()
	if err == nil {
		_, err = os.Stat(path)
	}
	if err != nil {
		logger.WarnContext(ctx, "menu helper not installed; widget menus will not open. Install it with install.zsh or bun run menu:install",
			"path", path, "error", err)
		return
	}
	scope := items.MenuScope(di.Sketchybar)
	for ctx.Err() == nil {
		ran, err := runMenuHelperOnce(ctx, logger, path, scope)
		if ctx.Err() != nil {
			return
		}
		if err != nil && errors.Is(err, errMenuHelperSetup) {
			logger.WarnContext(ctx, "native menu helper unavailable", "error", err)
			return
		}
		delay := menuHelperBackoff(ran)
		logger.WarnContext(ctx, "native menu helper exited; restarting", "error", err, "restart_in_ms", delay.Milliseconds())
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

var errMenuHelperSetup = errors.New("native menu setup failed")

func runMenuHelperOnce(ctx context.Context, logger *slog.Logger, path, scope string) (time.Duration, error) {
	socket, err := nativemenu.Prepare(scope)
	if err != nil {
		return 0, errors.Join(errMenuHelperSetup, err)
	}
	defer func() { _ = nativemenu.Remove(socket) }()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, "--socket", socket)
	cmd.Stderr = &stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	started := time.Now()
	if err := cmd.Start(); err != nil {
		return 0, errors.Join(errMenuHelperSetup, err)
	}
	logger.DebugContext(ctx, "native menu helper started", "pid", cmd.Process.Pid)
	err = cmd.Wait()
	if output := strings.TrimSpace(stderr.String()); output != "" && ctx.Err() == nil {
		logger.WarnContext(ctx, "native menu helper output", "stderr", output)
	}
	return time.Since(started), err
}
