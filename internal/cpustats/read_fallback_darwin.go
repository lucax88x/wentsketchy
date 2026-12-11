//go:build darwin && !cgo

package cpustats

import (
	"context"
	"fmt"

	"github.com/lucax88x/wentsketchy/internal/command"
)

// Read uses a finite top snapshot when the native collector is unavailable at build time.
func Read(ctx context.Context, runner command.Runner) (Load, error) {
	out, err := runner.Run(ctx, "top", "-l", "1", "-n", "0", "-F", "-R")
	if err != nil {
		return Load{}, fmt.Errorf("cpu: top snapshot: %w", err)
	}
	return parseTop(out)
}
