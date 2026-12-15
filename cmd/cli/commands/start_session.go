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
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
)

const sessionEndedMessage = "SketchyBar session ended or was replaced; stopping wentsketchy"
const sessionVerificationTimeoutReason = "session_verification_timeout"

type sessionError struct {
	reason string
	err    error
}

func (err *sessionError) Error() string {
	if err.err == nil {
		return sessionEndedMessage
	}
	return fmt.Sprintf("cannot verify SketchyBar session: %v", err.err)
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
	_, err := session.inventory(ctx, sessionCheckTimeout)
	return err
}

const sessionCheckTimeout = 3 * time.Second

func (session *barSession) verifiedInventory() func(context.Context) (query.Bar, error) {
	if session == nil {
		return nil
	}
	return func(ctx context.Context) (query.Bar, error) {
		return session.inventory(ctx, sessionCheckTimeout)
	}
}

func (session *barSession) inventory(ctx context.Context, timeout time.Duration) (query.Bar, error) {
	if session == nil {
		return query.Bar{}, ctx.Err()
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	delay := 25 * time.Millisecond
	for {
		if err := parent.Err(); err != nil {
			return query.Bar{}, err
		}
		bar, err := session.bar.QueryBar(ctx)
		if err == nil {
			// A delayed response must not leak a bare per-attempt deadline into
			// the event loop, where it would bypass recoverable session errors.
			if err := ctx.Err(); err != nil {
				return query.Bar{}, &sessionError{reason: sessionVerificationTimeoutReason, err: err}
			}
			if !slices.Contains(bar.Items, session.marker) {
				return query.Bar{}, &sessionError{reason: "session_marker_missing"}
			}
			return bar, nil
		}
		select {
		case <-ctx.Done():
			return query.Bar{}, &sessionError{reason: sessionVerificationTimeoutReason, err: errors.Join(ctx.Err(), err)}
		case <-time.After(delay):
		}
		delay = min(delay*2, 500*time.Millisecond)
	}
}

func openStartLock() (*os.File, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "wentsketchy")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, "start.lock"), os.O_CREATE|os.O_RDWR, 0600)
}

func acquireStartLock() (*os.File, error) {
	lock, err := openStartLock()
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

// stopStartOwner asks the running start, if any, to shut down and waits until it
// releases the lock. A reload can then start a replacement without a duplicate race.
func stopStartOwner(ctx context.Context) error {
	lock, err := openStartLock()
	if err != nil {
		return err
	}
	defer lock.Close()
	signalled := false
	for {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return fmt.Errorf("check subscriber lock %s: %w", lock.Name(), err)
		}
		if !signalled {
			var data [32]byte
			n, _ := lock.ReadAt(data[:], 0)
			pid, err := strconv.Atoi(strings.TrimSpace(string(data[:n])))
			if err != nil || pid <= 0 || pid == os.Getpid() {
				return fmt.Errorf("running wentsketchy start has no valid owner in %s", lock.Name())
			}
			if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
				return fmt.Errorf("stop running wentsketchy start (PID %d): %w", pid, err)
			}
			signalled = true
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("running wentsketchy start did not exit: %w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}
