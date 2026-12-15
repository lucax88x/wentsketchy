package commands

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const sessionRecoveryTimeout = 30 * time.Second
const sessionRecoveryPause = time.Minute

// recoverSession runs after the failed operation has released any widget locks.
// The serial loop performs no updates while verification is unavailable; its
// existing subscriber workers stay alive until recovery or normal shutdown.
func (loop *barLoop) recoverSession(ctx context.Context, failure error) error {
	if ctx.Err() != nil || !verificationUnavailable(failure) {
		return failure
	}
	loop.di.Logger.WarnContext(ctx, "session verification unavailable; pausing updates", "component", "start",
		"recovery_timeout", sessionRecoveryTimeout, "error", failure)
	started := time.Now()
	for attempt := 1; attempt <= 2; attempt++ {
		failure = loop.session.recoverWindow(ctx, failure)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if failure == nil {
			loop.reconcileAfterRecovery()
			loop.di.Logger.InfoContext(ctx, "session verification recovered; resuming updates", "component", "start",
				"attempt", attempt, "elapsed", time.Since(started))
			return nil
		}
		if !verificationUnavailable(failure) {
			return failure
		}
		if attempt == 1 {
			loop.di.Logger.WarnContext(ctx, "session verification still unavailable; waiting before final retry", "component", "start",
				"retry_delay", sessionRecoveryPause, "error", failure)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sessionRecoveryPause):
			}
			loop.di.Logger.InfoContext(ctx, "retrying session verification", "component", "start", "attempt", 2)
		}
	}
	return fmt.Errorf("%s: both recovery windows timed out: %w", sessionEndedMessage, failure)
}

func (session *barSession) recoverWindow(ctx context.Context, lastErr error) error {
	recovery, cancel := context.WithTimeout(ctx, sessionRecoveryTimeout)
	defer cancel()
	for {
		err := session.check(recovery)
		if err == nil {
			return nil
		}
		if verificationUnavailable(err) {
			lastErr = err
		} else if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		select {
		case <-recovery.Done():
			return &sessionError{reason: sessionVerificationTimeoutReason, err: errors.Join(recovery.Err(), lastErr)}
		case <-time.After(time.Second):
		}
	}
}

func verificationUnavailable(err error) bool {
	var sessionErr *sessionError
	return errors.As(err, &sessionErr) && sessionErr.reason == sessionVerificationTimeoutReason
}

func (loop *barLoop) reconcileAfterRecovery() {
	loop.aerospaceDirty = loop.di.Config.Cfg.Enabled("aerospace")
	loop.herdrDirty = loop.di.Config.Cfg.Enabled("herdr")
	loop.herdrRetryAfter = time.Time{}
	if loop.aerospaceDirty && loop.di.Config.Items.Aerospace != nil {
		loop.di.Aerospace.SetFocusedWorkspaceID("")
		loop.resyncFocus = true
	}
}
