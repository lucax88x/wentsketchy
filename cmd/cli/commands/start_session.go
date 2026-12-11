package commands

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

const sessionEndedMessage = "SketchyBar session ended or was replaced; stopping wentsketchy"

type sessionError struct {
	reason string
	err    error
}

func (err *sessionError) Error() string {
	if err.err == nil {
		return sessionEndedMessage
	}
	return fmt.Sprintf("%s: cannot verify session: %v", sessionEndedMessage, err.err)
}

func (err *sessionError) Unwrap() error { return err.err }

type barSession struct {
	bar    sketchybar.API
	marker string
}

func newBarSession(bar sketchybar.API) *barSession {
	return &barSession{bar: bar, marker: "wentsketchy.session." + rand.Text()}
}

// check never permits updates while the bar's session ownership is uncertain.
func (session *barSession) check(ctx context.Context) error {
	// First-use popup creation can briefly occupy SketchyBar's native event loop.
	// A valid response missing our marker still ends the session immediately.
	return session.checkWithin(ctx, 3*time.Second)
}

func (session *barSession) checkWithin(ctx context.Context, timeout time.Duration) error {
	if session == nil {
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	delay := 25 * time.Millisecond
	for {
		bar, err := session.bar.QueryBar(ctx)
		if err == nil {
			if !slices.Contains(bar.Items, session.marker) {
				return &sessionError{reason: "session_marker_missing"}
			}
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return &sessionError{reason: "session_verification_timeout", err: errors.Join(ctx.Err(), err)}
		case <-time.After(delay):
		}
		delay = min(delay*2, 500*time.Millisecond)
	}
}

func acquireStartLock() (*os.File, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "wentsketchy")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "start.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		defer lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, duplicateStartError(lock)
		}
		return nil, fmt.Errorf("acquire subscriber lock %s: %w", lock.Name(), err)
	}
	if err := writeLockOwner(lock); err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("record subscriber lock owner: %w", err)
	}
	return lock, nil
}

func writeLockOwner(lock *os.File) error {
	if err := lock.Truncate(0); err != nil {
		return err
	}
	_, err := fmt.Fprintln(lock, os.Getpid())
	return err
}

func duplicateStartError(lock *os.File) error {
	var data [32]byte
	n, _ := lock.ReadAt(data[:], 0)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data[:n])))
	if err == nil && pid > 0 {
		return fmt.Errorf("another wentsketchy start is running (PID %d); startup aborted", pid)
	}
	return fmt.Errorf("another wentsketchy start is running (lock %s); startup aborted", lock.Name())
}
