package items

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

//nolint:gochecknoglobals // Coordinate goroutines as well as fresh callback processes using flock.
var popupLock = make(chan struct{}, 1)

func withPopupLock(ctx context.Context, action func() error) error {
	select {
	case popupLock <- struct{}{}:
		defer func() { <-popupLock }()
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
	lock, err := os.OpenFile(filepath.Join(dir, "popup.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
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
