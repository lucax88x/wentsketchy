package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"time"

	"github.com/lucax88x/wentsketchy/internal/logging"
)

// Runner executes a program with the caller's cancellation context.
type Runner interface {
	Run(ctx context.Context, name string, arg ...string) (string, error)
}

type Command struct {
	logger *slog.Logger
}

func NewCommand(logger *slog.Logger) *Command {
	return &Command{
		logger,
	}
}

func (c Command) Run(ctx context.Context, name string, arg ...string) (string, error) {
	start := time.Now()
	cmd := exec.CommandContext(ctx, name, arg...)
	cmd.WaitDelay = time.Second
	var stderr logging.Capture
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	operation, outcome := "", "success"
	if len(arg) > 0 {
		operation = arg[0]
	}
	if err != nil {
		outcome = "error"
	}
	exitCode := -1
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	c.logger.DebugContext(ctx, "external command completed", "program", name, "operation", operation,
		"duration_ms", float64(time.Since(start).Microseconds())/1000, "outcome", outcome,
		"exit_code", exitCode)
	if err != nil {
		return "", fmt.Errorf("run %s %s: %w; stderr=%q", name, operation, errors.Join(ctx.Err(), err), stderr.String())
	}
	return string(out), nil
}

func (c Command) RunBufferized(ctx context.Context, name string, arg ...string) (bytes.Buffer, error) {
	out, err := c.Run(ctx, name, arg...)
	return *bytes.NewBufferString(out), err
}
