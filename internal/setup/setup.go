package setup

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/spf13/viper"
)

type ExecutionResult = int

const (
	Ok    ExecutionResult = 0
	NotOk ExecutionResult = -1
)

type ProgramExecutor func(ctx context.Context, logger *slog.Logger) error

type ExecutorBuilder func(
	viper *viper.Viper,
	console *console.Console,
) ProgramExecutor

// logLevel follows Cobra's bound flag after command-line arguments are parsed.
type logLevel struct{ config *viper.Viper }

func (level logLevel) Level() slog.Level {
	if level.config.GetBool("debug") {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

func Run(buildExecutor ExecutorBuilder) ExecutionResult {
	start := time.Now()
	config := viper.New()

	path, pathErr := logging.DefaultPath()
	logger := logging.New(os.Stderr, logLevel{config: config}, path)
	logging.SetInvocation(logger, "cli")
	ctx := context.Background()
	defer logging.Panic(ctx, logger.With("component", "cli"))
	if pathErr != nil {
		logger.WarnContext(ctx, "cannot locate log directory", "component", "logging", "error", pathErr)
	}

	console := &console.Console{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}

	err := buildExecutor(config, console)(ctx, logger)

	if err != nil {
		logger.ErrorContext(ctx, "command completed", "component", "cli", "outcome", "error",
			"duration_ms", float64(time.Since(start).Microseconds())/1000, "error", err)
		return NotOk
	}

	logger.DebugContext(ctx, "command completed", "component", "cli", "outcome", "success",
		"duration_ms", float64(time.Since(start).Microseconds())/1000)

	return Ok
}
