//go:build !darwin

package cpustats

import (
	"context"
	"errors"

	"github.com/lucax88x/wentsketchy/internal/command"
)

// Read is unsupported outside macOS; pure parsing tests remain portable.
func Read(ctx context.Context, _ command.Runner) (Load, error) {
	if ctx.Err() != nil {
		return Load{}, ctx.Err()
	}
	return Load{}, errors.New("cpu: collection requires macOS")
}
