package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
	"github.com/lucax88x/wentsketchy/internal/homedir"
)

// The theme and style picked from the menu are recorded beside config.yaml.
const (
	themeStateFile = ".wentsketchy-theme"
	styleStateFile = ".wentsketchy-style"
)

func validateTheme(name string) error {
	if name == "" {
		return nil
	}
	if _, ok := settings.LookupTheme(name); !ok {
		return fmt.Errorf("config: theme must be one of %s, got %q",
			strings.Join(settings.ThemeNames(), ", "), name)
	}
	return nil
}

func validateStyle(name string) error {
	if name == "" {
		return nil
	}
	if _, ok := settings.LookupStyle(name); !ok {
		return fmt.Errorf("config: style must be one of %s, got %q",
			strings.Join(settings.StyleNames(), ", "), name)
	}
	return nil
}

func statePath(file string) (string, error) {
	dir, err := homedir.Get()
	if err != nil {
		return "", fmt.Errorf("config: appearance state: %w", err)
	}
	return filepath.Join(dir, file), nil
}

func readState(file string) string {
	path, err := statePath(file)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func writeState(file, value string) error {
	path, err := statePath(file)
	if err != nil {
		return err
	}
	// Write and rename so concurrent readers never observe a partial name.
	temp := path + ".tmp"
	if err := os.WriteFile(temp, []byte(value+"\n"), 0600); err != nil {
		return fmt.Errorf("config: save %s: %w", file, err)
	}
	if err := os.Rename(temp, path); err != nil {
		return errors.Join(fmt.Errorf("config: save %s: %w", file, err), os.Remove(temp))
	}
	return nil
}

// SelectedTheme returns the theme picked from the menu, or "" when none was
// picked or the recorded name is no longer a built-in theme.
func SelectedTheme() string {
	theme, ok := settings.LookupTheme(readState(themeStateFile))
	if !ok {
		return ""
	}
	return theme.Name
}

// SaveSelectedTheme records a theme so later startups and callbacks use it.
func SaveSelectedTheme(name string) error {
	theme, ok := settings.LookupTheme(name)
	if !ok {
		return fmt.Errorf("config: unknown theme %q; available: %s", name, strings.Join(settings.ThemeNames(), ", "))
	}
	return writeState(themeStateFile, theme.Name)
}

// SelectedStyle returns the style picked from the menu, or "" when none was
// picked or the recorded name is no longer a built-in style.
func SelectedStyle() string {
	style, ok := settings.LookupStyle(readState(styleStateFile))
	if !ok {
		return ""
	}
	return style.Name
}

// SaveSelectedStyle records a style so later startups and callbacks use it.
func SaveSelectedStyle(name string) error {
	style, ok := settings.LookupStyle(name)
	if !ok {
		return fmt.Errorf("config: unknown style %q; available: %s", name, strings.Join(settings.StyleNames(), ", "))
	}
	return writeState(styleStateFile, style.Name)
}

// ActiveTheme resolves the menu selection first, then config.yaml's theme, then the default.
func (cfg *Cfg) ActiveTheme() settings.Theme {
	for _, name := range []string{SelectedTheme(), cfg.Theme} {
		if theme, ok := settings.LookupTheme(name); ok {
			return theme
		}
	}
	theme, _ := settings.LookupTheme(settings.DefaultTheme)
	return theme
}

// ActiveStyle resolves the menu selection first, then config.yaml's style, then the default.
func (cfg *Cfg) ActiveStyle() settings.Style {
	for _, name := range []string{SelectedStyle(), cfg.Style} {
		if style, ok := settings.LookupStyle(name); ok {
			return style
		}
	}
	style, _ := settings.LookupStyle(settings.DefaultStyle)
	return style
}

// Settings resolves defaults, the active theme and style, then explicit overrides.
// The colors and border overrides tune the theme and style config.yaml names (or
// the defaults); a different combination picked from the menu is shown as designed.
func (cfg *Cfg) Settings() settings.Settings {
	theme, style := cfg.ActiveTheme(), cfg.ActiveStyle()
	resolved := style.Apply(theme.Apply(settings.Defaults()))
	if theme.Name != cfg.configuredTheme() || style.Name != cfg.configuredStyle() {
		return resolved
	}
	return cfg.Border.Apply(cfg.Colors.Apply(resolved))
}

func (cfg *Cfg) configuredTheme() string {
	if theme, ok := settings.LookupTheme(cfg.Theme); ok {
		return theme.Name
	}
	return settings.DefaultTheme
}

func (cfg *Cfg) configuredStyle() string {
	if style, ok := settings.LookupStyle(cfg.Style); ok {
		return style.Name
	}
	return settings.DefaultStyle
}
