//go:build !darwin || !cgo

package sketchybar

import (
	"errors"
	"log/slog"
)

// NewMachTransport needs macOS and cgo; NewTransport then falls back to the CLI.
func NewMachTransport(_ *slog.Logger, _ string) (Transport, error) {
	return nil, errors.New("sketchybar: mach transport requires macOS with cgo")
}
