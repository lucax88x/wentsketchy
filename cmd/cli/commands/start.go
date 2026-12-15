package commands

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"

	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"

	"github.com/lucax88x/wentsketchy/internal/herdr"
	"github.com/lucax88x/wentsketchy/internal/logging"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"

	"github.com/lucax88x/wentsketchy/internal/wentsketchy"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewStartCmd(
	ctx context.Context,
	logger *slog.Logger,
	viper *viper.Viper,
	console *console.Console,
) *cobra.Command {
	startCmd := &cobra.Command{
		Use:   "start",
		Short: "start wentsketchy",
		RunE: func(_ *cobra.Command, args []string) error {
			return runner.RunCmdE(ctx, logger, viper, console, args, runStartCmd())
		},
	}

	startCmd.SetOut(console.Stdout)
	startCmd.SetErr(console.Stderr)

	return startCmd
}

func runStartCmd() runner.RunE {
	return func(
		ctx context.Context,
		_ *console.Console,
		_ []string,
		di *wentsketchy.Wentsketchy,
	) error {
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		di.Logger.InfoContext(ctx, "start initializing", "component", "start")
		err := startSession(ctx, di)
		reason := "completed"
		var sessionErr *sessionError
		switch {
		case ctx.Err() != nil:
			reason = "cancelled"
		case errors.As(err, &sessionErr):
			reason = sessionErr.reason
		case err != nil:
			reason = "startup_failed"
		}
		di.Logger.InfoContext(ctx, "start stopped", "component", "start", "reason", reason,
			"cancellation", context.Cause(ctx))
		return err
	}
}

func startSession(ctx context.Context, di *wentsketchy.Wentsketchy) error {
	cfg := di.Config.Cfg
	if !cfg.Enabled("aerospace") && !cfg.Enabled("herdr") && !cfg.Enabled("cpu") &&
		!cfg.Enabled("date") && !cfg.Enabled("wifi") {
		if err := di.Config.Init(ctx); err != nil {
			return err
		}
		prewarmPopups(ctx, di)
		return nil
	}
	lock, err := acquireStartLock()
	if err != nil {
		return err
	}
	defer lock.Close()
	if cfg.Enabled("aerospace") {
		if err := di.Aerospace.RefreshTree(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			di.Logger.WarnContext(ctx, "initial AeroSpace refresh failed; will retry", "component", "aerospace", "error", err)
		}
	}
	session := newBarSession(di.Sketchybar)
	if err = di.Config.InitSession(ctx, session.marker); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	return runSubscribers(ctx, di, session)
}

func runSubscribers(ctx context.Context, di *wentsketchy.Wentsketchy, session *barSession) error {
	// Applying and drawing a full initial widget batch can keep SketchyBar's
	// native event loop busy longer than a normal runtime refresh.
	if _, err := session.inventory(ctx, 30*time.Second); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		workers.Wait()
		di.Logger.InfoContext(ctx, "subscribers stopped and reaped", "component", "start")
	}()
	var aerospaceEvents chan barEvent
	var herdrEvents chan herdr.Change
	popupEvents := make(chan popupwatch.Entry, 16)
	popups := items.NewPopupWatcher(di.Sketchybar)
	workers.Go(func() {
		defer logging.Panic(ctx, di.Logger.With("component", "popup_watcher"))
		if err := popups.Listen(ctx, popupEvents); err != nil && ctx.Err() == nil {
			di.Logger.WarnContext(ctx, "popup pointer watcher unavailable", "component", "popup_watcher", "error", err)
		}
	})
	workers.Go(func() {
		defer logging.Panic(ctx, di.Logger.With("component", "popup"))
		prewarmPopups(ctx, di)
	})
	if di.Config.Cfg.Popups.Native {
		workers.Go(func() {
			defer logging.Panic(ctx, di.Logger.With("component", "native_menu"))
			runMenuHelper(ctx, di)
		})
	}
	if di.Config.Cfg.Enabled("aerospace") {
		aerospaceEvents = make(chan barEvent, 1)
		workers.Go(func() {
			defer logging.Panic(ctx, di.Logger.With("component", "aerospace"))
			subscribe(ctx, di, aerospaceEvents)
		})
	}
	if di.Config.Cfg.Enabled("herdr") {
		herdrEvents = make(chan herdr.Change, 1)
		workers.Go(func() {
			defer logging.Panic(ctx, di.Logger.With("component", "herdr"))
			di.Herdr.Watch(ctx, herdrEvents)
		})
	}
	marker := ""
	if session != nil {
		marker = session.marker
	}
	di.Logger.InfoContext(ctx, "start ready", "component", "start", "session_marker", marker)
	err := (&barLoop{di: di, session: session, popups: popups, popupEvents: popupEvents}).run(ctx, aerospaceEvents, herdrEvents)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

type barLoop struct {
	di              *wentsketchy.Wentsketchy
	session         *barSession
	aerospaceDirty  bool
	resyncFocus     bool
	subscribed      bool
	herdrDirty      bool
	herdrConnected  bool
	herdrRetryAfter time.Time
	popups          *items.PopupWatcher
	popupEvents     <-chan popupwatch.Entry
}

func (loop *barLoop) run(ctx context.Context, aerospaceEvents <-chan barEvent, herdrEvents <-chan herdr.Change) error {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	refresh := time.NewTimer(100 * time.Millisecond)
	refresh.Stop()
	var scheduled time.Time
	var refreshC <-chan time.Time
	defer refresh.Stop()
	health := time.NewTicker(time.Second)
	defer health.Stop()
	for {
		next := loop.nextRefresh(time.Now())
		switch {
		case next.IsZero() && refreshC != nil:
			refresh.Stop()
			refreshC = nil
		case !next.IsZero() && (refreshC == nil || next.Before(scheduled)):
			refresh.Reset(time.Until(next))
			scheduled, refreshC = next, refresh.C
		}
		var err error
		select {
		case <-ctx.Done():
			return nil
		case <-health.C:
			err = loop.session.check(ctx)
		case <-ticker.C:
			loop.aerospaceDirty = aerospaceEvents != nil
			loop.herdrDirty = loop.herdrConnected
		case <-refreshC:
			refreshC = nil
			err = loop.refresh(ctx)
		case entry := <-loop.popupEvents:
			loop.popups.Update(entry)
		case change := <-herdrEvents:
			err = loop.herdrChange(ctx, change)
		case event := <-aerospaceEvents:
			err = loop.aerospaceEvent(ctx, event)
		}
		if err != nil {
			if err := loop.recoverSession(ctx, err); err != nil {
				return err
			}
		}
	}
}

func (loop *barLoop) aerospaceEvent(ctx context.Context, event barEvent) error {
	if event.Kind == "" && loop.di.Config.Items.Aerospace != nil {
		if loop.subscribed {
			loop.di.Config.Items.Aerospace.InvalidateLayout()
		}
		loop.subscribed = true
		loop.di.Aerospace.SetFocusedWorkspaceID("")
		loop.resyncFocus = true
	}
	if event.Kind == "focus-changed" {
		loop.resyncFocus = false
	}
	if event.Kind == "focused-workspace-changed" {
		// A workspace switch can also follow a move to another monitor.
		loop.aerospaceDirty = true
	}
	if event.Kind == "window-detected" || event.Kind == "" {
		loop.aerospaceDirty = true
		return nil
	}
	return loop.refreshAerospace(ctx, event)
}

func (loop *barLoop) nextRefresh(now time.Time) time.Time {
	var next time.Time
	if loop.aerospaceDirty || loop.popups.Active() || (loop.herdrDirty && !loop.herdrRetryAfter.After(now)) {
		next = now.Add(100 * time.Millisecond)
	}
	if loop.herdrDirty && loop.herdrRetryAfter.After(now) && (next.IsZero() || loop.herdrRetryAfter.Before(next)) {
		return loop.herdrRetryAfter
	}
	return next
}

func (loop *barLoop) refresh(ctx context.Context) error {
	if err := loop.checkPopups(ctx); err != nil {
		return err
	}
	return loop.flush(ctx)
}

func (loop *barLoop) checkPopups(ctx context.Context) error {
	if loop.popups == nil {
		return nil
	}
	err := loop.popups.Check(ctx, loop.session.verifiedInventory())
	var sessionErr *sessionError
	if errors.As(err, &sessionErr) {
		return err
	}
	// A transient native query failure must not stop the bar's subscribers.
	loop.logError(ctx, "popup_check", err)
	return nil
}

func (loop *barLoop) logError(ctx context.Context, operation string, err error) {
	if err != nil && ctx.Err() == nil {
		loop.di.Logger.ErrorContext(ctx, "bar operation failed", "component", "start", "operation", operation, "error", err)
	}
}

func (loop *barLoop) herdrChange(ctx context.Context, change herdr.Change) error {
	switch {
	case change.Err != nil:
		loop.herdrConnected, loop.herdrDirty = false, false
		loop.logError(ctx, "herdr_subscription", change.Err)
		return loop.renderHerdr(ctx, nil, false)
	case change.Snapshot:
		loop.herdrConnected, loop.herdrDirty = true, false
		return loop.renderHerdr(ctx, change.Agents, true)
	case loop.herdrConnected:
		loop.herdrDirty = true
	}
	return nil
}

func (loop *barLoop) flush(ctx context.Context) error {
	if loop.aerospaceDirty {
		loop.aerospaceDirty = false
		if err := loop.refreshAerospace(ctx, barEvent{}); err != nil {
			return err
		}
	}
	if loop.herdrDirty && !time.Now().Before(loop.herdrRetryAfter) {
		loop.herdrDirty = false
		agents, err := loop.di.Herdr.List(ctx)
		loop.logError(ctx, "herdr_list", err)
		return loop.renderHerdr(ctx, agents, err == nil)
	}
	return nil
}

func (loop *barLoop) refreshAerospace(ctx context.Context, event barEvent) error {
	if err := loop.session.check(ctx); err != nil {
		return err
	}
	err := refreshAerospace(ctx, loop.di, event)
	if err == nil && loop.resyncFocus && event.Kind == "" {
		focused, queryErr := loop.di.Aerospace.FocusedWindow(ctx)
		if queryErr == nil {
			err = loop.di.Config.Items.Aerospace.FocusWindow(ctx, focused)
			loop.resyncFocus = err != nil
		}
	}
	loop.logError(ctx, "aerospace_refresh:"+event.Kind, err)
	return nil
}

func (loop *barLoop) renderHerdr(ctx context.Context, agents []herdr.Agent, available bool) error {
	err := loop.di.Config.Items.Herdr.RenderWithInventory(ctx, agents, available, loop.session.verifiedInventory())
	var sessionErr *sessionError
	if errors.As(err, &sessionErr) {
		return err
	}
	loop.logError(ctx, "herdr_render", err)
	if err != nil && loop.herdrConnected {
		loop.herdrDirty = true
		loop.herdrRetryAfter = time.Now().Add(time.Second)
	} else {
		loop.herdrRetryAfter = time.Time{}
	}
	return nil
}

func refreshAerospace(ctx context.Context, di *wentsketchy.Wentsketchy, event barEvent) error {
	input := &args.In{Name: items.AerospaceName, Event: "space_windows_change"}
	if event.Workspace != "" && event.Kind != "window-detected" {
		di.Aerospace.SetFocusedWorkspaceID(event.Workspace)
	}
	if event.Kind == "focused-workspace-changed" {
		input.Event = "aerospace_workspace_change"
		data, _ := json.Marshal(map[string]string{"focused": event.Workspace, "prev": event.Prev})
		input.Info = string(data)
	}
	if event.Kind != "focus-changed" {
		return di.Config.Update(ctx, input)
	}
	return di.Config.Items.Aerospace.FocusWindow(ctx, event.Window)
}

type barEvent struct {
	Kind      string `json:"_event"`
	Workspace string `json:"workspace"`
	Prev      string `json:"prevWorkspace"`
	Window    int    `json:"windowId"`
}

func subscribe(ctx context.Context, di *wentsketchy.Wentsketchy, events chan<- barEvent) {
	delay := time.Second
	for ctx.Err() == nil {
		di.Logger.DebugContext(ctx, "subscription attempt", "component", "aerospace")
		healthy, err := subscribeOnce(ctx, di.Logger.With("component", "aerospace"), events)
		if healthy {
			delay = time.Second
		}
		if ctx.Err() != nil {
			return
		}
		di.Logger.WarnContext(ctx, "AeroSpace subscription ended; reconnecting", "component", "aerospace", "error", err, "retry_delay", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

// subscribeOnce never returns until its child has been reaped.
func subscribeOnce(ctx context.Context, logger *slog.Logger, events chan<- barEvent) (bool, error) {
	parentCtx := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	started := time.Now()
	cmd := exec.CommandContext(ctx, "aerospace", "subscribe",
		"focus-changed", "focused-monitor-changed", "focused-workspace-changed", "window-detected")
	cmd.WaitDelay = time.Second
	var stderr logging.Capture
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		_ = out.Close()
		return false, err
	}
	logger.InfoContext(ctx, "subscriber started", "child_pid", cmd.Process.Pid)
	eventCount := 0
	send := func(event barEvent) bool {
		select {
		case events <- event:
			return true
		case <-ctx.Done():
			return false
		}
	}
	_ = send(barEvent{})
	healthy := false
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		var event barEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil || event.Kind == "" {
			logger.WarnContext(ctx, "malformed subscriber event", "child_pid", cmd.Process.Pid,
				"error", err, "line", string(scanner.Bytes()[:min(len(scanner.Bytes()), 4096)]))
			continue
		}
		healthy = true
		eventCount++
		logger.DebugContext(ctx, "subscriber event", "event", event.Kind, "workspace", event.Workspace,
			"window_id", event.Window, "child_pid", cmd.Process.Pid)
		if !send(event) {
			break
		}
	}
	cancel()
	_ = out.Close()
	waitErr := cmd.Wait()
	err = errors.Join(scanner.Err(), waitErr)
	reason := "stream_closed"
	if parentCtx.Err() != nil {
		reason = "cancelled"
	} else if err != nil {
		reason = "child_or_stream_error"
	}
	logger.DebugContext(parentCtx, "subscriber reaped", "child_pid", cmd.Process.Pid,
		"duration_ms", float64(time.Since(started).Microseconds())/1000, "event_count", eventCount,
		"reason", reason, "exit_code", cmd.ProcessState.ExitCode(), "stderr", stderr.String())
	if err != nil {
		return healthy, fmt.Errorf("subscription %s: %w; stderr=%q", reason, err, stderr.String())
	}
	return healthy, nil
}

// prewarmPopups creates popup windows once per bar start. Failure only costs
// speed: each popup still creates its items and windows when first clicked.
func prewarmPopups(ctx context.Context, di *wentsketchy.Wentsketchy) {
	started := time.Now()
	err := items.PrewarmPopups(ctx, di.Sketchybar)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		di.Logger.WarnContext(ctx, "popup prewarm failed", "component", "popup", "error", err)
		return
	}
	di.Logger.DebugContext(ctx, "popups prewarmed", "component", "popup",
		"duration_ms", float64(time.Since(started).Microseconds())/1000)
}
