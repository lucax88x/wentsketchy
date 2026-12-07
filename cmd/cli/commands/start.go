package commands

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"

	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"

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
		cfg := di.Config.Cfg
		enabled := false
		for _, group := range [][]string{cfg.Left, cfg.Center, cfg.Right, cfg.LeftNotch, cfg.RightNotch} {
			enabled = enabled || slices.Contains(group, "aerospace")
		}
		if !enabled {
			return di.Config.Init(ctx)
		}
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(dir, "wentsketchy")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		lock, err := os.OpenFile(filepath.Join(dir, "start.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		defer lock.Close()
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return fmt.Errorf("acquire subscriber lock: %w", err)
		}
		if err := di.Aerospace.RefreshTree(ctx); err != nil {
			return err
		}
		if err = di.Config.Init(ctx); err != nil {
			return err
		}
		events := make(chan barEvent, 1)
		done := make(chan struct{})
		go func() { defer close(done); subscribe(ctx, di, events) }()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		refresh := time.NewTicker(100 * time.Millisecond)
		defer refresh.Stop()
		dirty := false
		for {
			var event barEvent
			select {
			case <-ctx.Done():
				<-done
				return nil
			case <-ticker.C:
			case <-refresh.C:
				if !dirty {
					continue
				}
				dirty = false
			case event = <-events:
				if event.Kind == "window-detected" || event.Kind == "" {
					dirty = true
					continue
				}
			}
			input := &args.In{Name: items.AerospaceName, Event: "space_windows_change"}
			if event.Workspace != "" && event.Kind != "window-detected" {
				di.Aerospace.SetFocusedWorkspaceID(event.Workspace)
			}
			if event.Kind == "focused-workspace-changed" {
				input.Event = "aerospace_workspace_change"
				data, _ := json.Marshal(map[string]string{"focused": event.Workspace, "prev": event.Prev})
				input.Info = string(data)
			}
			if event.Kind == "focus-changed" {
				var batch []string
				for id := range di.Aerospace.GetTree().IndexedWindows {
					color := settings.Sketchybar.Aerospace.WindowColor
					if id == event.Window {
						color = settings.Sketchybar.Aerospace.WindowFocusedColor
					}
					batch = append(batch, "--set", fmt.Sprintf("aerospace.window.%d", id), "icon.color="+color)
				}
				err = di.Sketchybar.Run(ctx, batch)
			} else {
				err = di.Config.Update(ctx, input)
			}
			if err != nil {
				di.Logger.Error("refresh bar", "error", err)
			}
		}
	}
}

type barEvent struct {
	Kind      string `json:"_event"`
	Workspace string
	Prev      string `json:"prevWorkspace"`
	Window    int    `json:"windowId"`
}

func subscribe(ctx context.Context, di *wentsketchy.Wentsketchy, events chan<- barEvent) {
	delay := time.Second
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, "aerospace", "subscribe", "focus-changed", "focused-monitor-changed", "focused-workspace-changed", "window-detected")
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			select {
			case events <- barEvent{}:
			case <-ctx.Done():
			}
			scanner := bufio.NewScanner(out)
			for scanner.Scan() {
				var e barEvent
				if json.Unmarshal(scanner.Bytes(), &e) == nil {
					delay = time.Second
					select {
					case events <- e:
					case <-ctx.Done():
					}
				}
			}
			if scanner.Err() != nil {
				_ = cmd.Process.Kill()
			}
			out.Close()
			err = cmd.Wait()
		}
		if ctx.Err() != nil {
			return
		}
		di.Logger.Warn("AeroSpace subscription ended", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}
