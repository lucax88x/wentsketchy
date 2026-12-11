package herdr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

//nolint:gochecknoglobals // flock coordinates processes; this semaphore also coordinates Go callers and the race detector.
var uiLock = make(chan struct{}, 1)

// WithLock serializes popup callbacks and the start loop's Herdr batches.
func WithLock(ctx context.Context, action func() error) error {
	select {
	case uiLock <- struct{}{}:
		defer func() { <-uiLock }()
	case <-ctx.Done():
		return ctx.Err()
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "wentsketchy")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, "herdr.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return action()
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
