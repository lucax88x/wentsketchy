// Package logging provides console and JSON file diagnostics for callbacks and workers.
package logging

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"

	"github.com/lmittmann/tint"
)

type invocation struct {
	mu    sync.RWMutex
	attrs []slog.Attr
}

type handler struct {
	sinks []slog.Handler
	meta  *invocation
}

// New records JSON Debug diagnostics on disk and readable text on stderr.
// consoleLevel applies only to stderr.
// The file is opened lazily, so help and failing commands use the same setup.
func New(stderr io.Writer, consoleLevel slog.Leveler, path string) *slog.Logger {
	writer := &rotatingWriter{path: path, limit: 10 * 1024 * 1024, backups: 5}
	console := tint.NewTextHandler(stderr, &tint.Options{Level: consoleLevel, NoColor: os.Getenv("NO_COLOR") != ""})
	file := slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: slog.LevelDebug})
	meta := &invocation{}
	base := []slog.Attr{slog.Int("pid", os.Getpid()), slog.String("invocation_id", rand.Text())}
	writer.report = func(err error) {
		record := errorRecord("log file unavailable; using console", err)
		record.AddAttrs(base...)
		meta.mu.RLock()
		record.AddAttrs(meta.attrs...)
		meta.mu.RUnlock()
		_ = console.Handle(context.Background(), record)
	}
	return slog.New((&handler{sinks: []slog.Handler{console, file}, meta: meta}).WithAttrs(base))
}

// DefaultPath follows macOS's per-user log directory.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", "wentsketchy", "wentsketchy.jsonl"), nil
}

// SetInvocation updates metadata shared by loggers already captured by commands.
// Call before executing the command or starting workers.
func SetInvocation(logger *slog.Logger, command string, attrs ...slog.Attr) {
	h, ok := logger.Handler().(*handler)
	if !ok {
		return
	}
	h.meta.mu.Lock()
	defer h.meta.mu.Unlock()
	h.meta.attrs = append([]slog.Attr{slog.String("command", command)}, attrs...)
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, sink := range h.sinks {
		if sink.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	record = record.Clone()
	h.meta.mu.RLock()
	record.AddAttrs(h.meta.attrs...)
	h.meta.mu.RUnlock()
	var result error
	for _, sink := range h.sinks {
		if sink.Enabled(ctx, record.Level) {
			err := sink.Handle(ctx, record.Clone())
			result = errors.Join(result, err)
			if err != nil && !h.sinks[0].Enabled(ctx, record.Level) {
				// Preserve file-only diagnostics if persistence becomes unavailable.
				result = errors.Join(result, h.sinks[0].Handle(ctx, record.Clone()))
			}
		}
	}
	return result
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &handler{meta: h.meta}
	for _, sink := range h.sinks {
		next.sinks = append(next.sinks, sink.WithAttrs(attrs))
	}
	return next
}

func (h *handler) WithGroup(name string) slog.Handler {
	next := &handler{meta: h.meta}
	for _, sink := range h.sinks {
		next.sinks = append(next.sinks, sink.WithGroup(name))
	}
	return next
}

// Panic must be deferred directly at the application or goroutine boundary.
// It saves the stack synchronously and preserves Go's fatal panic behavior.
func Panic(ctx context.Context, logger *slog.Logger) {
	if value := recover(); value != nil {
		logger.ErrorContext(ctx, "panic", "panic", fmt.Sprint(value), "stack", string(debug.Stack()))
		panic(value)
	}
}
