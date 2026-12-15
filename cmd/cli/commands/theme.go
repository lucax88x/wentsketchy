package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/cmd/cli/console"
	"github.com/lucax88x/wentsketchy/cmd/cli/runner"
	"github.com/lucax88x/wentsketchy/internal/wentsketchy"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// A theme change waits for the running start to shut down before reloading.
const themeApplyTimeout = 20 * time.Second

func NewThemeMenuCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use: items.ThemeMenuCommand + " " + items.ThemeToggleAction + "|" + items.ThemeCloseAction + "|" +
			items.ThemeSelectAction + " <theme>|" + items.StyleSelectAction + " <style>",
		Short: "Show the theme picker of the main icon", Args: themeMenuArgs,
		RunE: func(_ *cobra.Command, argv []string) error {
			timeout := 8 * time.Second
			if len(argv) == 2 {
				timeout = themeApplyTimeout
			}
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, _ *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				switch argv[0] {
				case items.ThemeSelectAction:
					return applyTheme(ctx, di, argv[1])
				case items.StyleSelectAction:
					return applyStyle(ctx, di, argv[1])
				}
				if !di.Config.Cfg.Enabled("main_icon") {
					return nil
				}
				if tryNativeMenu(ctx, di, argv[0], func() error {
					return di.Config.Items.MainIcon.NativeThemeMenu(ctx, di.Sketchybar)
				}) {
					return nil
				}
				return di.Config.Items.MainIcon.ThemeMenu(ctx, di.Sketchybar, argv[0])
			})
		},
	}
}

func themeMenuArgs(_ *cobra.Command, argv []string) error {
	if len(argv) == 1 && (argv[0] == items.ThemeToggleAction || argv[0] == items.ThemeCloseAction) {
		return nil
	}
	if len(argv) == 2 && (argv[0] == items.ThemeSelectAction || argv[0] == items.StyleSelectAction) {
		return nil
	}
	return errors.New("expected " + items.ThemeToggleAction + ", " + items.ThemeCloseAction + ", " +
		items.ThemeSelectAction + " <theme>, or " + items.StyleSelectAction + " <style>")
}

// NewThemeCmd lists the themes, or applies one by name.
func NewThemeCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use:   "theme [name]",
		Short: "List themes, or switch to one and reload SketchyBar",
		Long:  "Available themes: " + strings.Join(settings.ThemeNames(), ", "),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, themeApplyTimeout)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, output *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				if len(argv) == 1 {
					return applyTheme(ctx, di, argv[0])
				}
				for _, theme := range settings.Themes() {
					marker := " "
					if theme.Name == settings.Sketchybar.Theme {
						marker = "*"
					}
					fmt.Fprintf(output.Stdout, "%s %-18s %s\n", marker, theme.Name, theme.Description)
				}
				return nil
			})
		},
	}
}

// NewStyleCmd lists the frame styles, or applies one by name.
func NewStyleCmd(ctx context.Context, logger *slog.Logger, viper *viper.Viper, output *console.Console) *cobra.Command {
	return &cobra.Command{
		Use:   "style [name]",
		Short: "List frame styles, or switch to one and reload SketchyBar",
		Long:  "Available styles: " + strings.Join(settings.StyleNames(), ", "),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, argv []string) error {
			ctx, cancel := context.WithTimeout(ctx, themeApplyTimeout)
			defer cancel()
			return runner.RunCmdE(ctx, logger, viper, output, argv, func(
				ctx context.Context, output *console.Console, argv []string, di *wentsketchy.Wentsketchy,
			) error {
				if len(argv) == 1 {
					return applyStyle(ctx, di, argv[0])
				}
				for _, style := range settings.Styles() {
					marker := " "
					if style.Name == settings.Sketchybar.Style.Name {
						marker = "*"
					}
					fmt.Fprintf(output.Stdout, "%s %-18s %s\n", marker, style.Name, style.Description)
				}
				return nil
			})
		},
	}
}

func applyTheme(ctx context.Context, di *wentsketchy.Wentsketchy, name string) error {
	if _, ok := settings.LookupTheme(name); !ok {
		return fmt.Errorf("theme: unknown theme %q; available: %s", name, strings.Join(settings.ThemeNames(), ", "))
	}
	return applyAppearance(ctx, di, "theme", name, config.SaveSelectedTheme)
}

func applyStyle(ctx context.Context, di *wentsketchy.Wentsketchy, name string) error {
	if _, ok := settings.LookupStyle(name); !ok {
		return fmt.Errorf("style: unknown style %q; available: %s", name, strings.Join(settings.StyleNames(), ", "))
	}
	return applyAppearance(ctx, di, "style", name, config.SaveSelectedStyle)
}

// applyAppearance saves the selection, then reloads SketchyBar so every widget is
// recreated with the new settings. The running start is stopped first, so the
// start launched by sketchybarrc acquires the lock instead of exiting as a duplicate.
func applyAppearance(
	ctx context.Context, di *wentsketchy.Wentsketchy, kind, name string, save func(string) error,
) error {
	if di.Config.Cfg.Enabled("main_icon") {
		if err := di.Config.Items.MainIcon.CloseThemeMenu(ctx, di.Sketchybar); err != nil {
			di.Logger.WarnContext(ctx, kind+": could not close menu", "error", err)
		}
	}
	if err := save(name); err != nil {
		return err
	}
	di.Logger.InfoContext(ctx, kind+" selected; reloading", "component", "theme", kind, name)
	if err := stopStartOwner(ctx); err != nil {
		return fmt.Errorf("%s: %w", kind, err)
	}
	if err := di.Sketchybar.Run(ctx, []string{"--reload"}); err != nil {
		return fmt.Errorf("%s: reload sketchybar: %w", kind, err)
	}
	return nil
}
