package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/homedir"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"gopkg.in/yaml.v2"
)

type Cfg struct {
	Left       []string  `yaml:"left"`
	Center     []string  `yaml:"center"`
	Right      []string  `yaml:"right"`
	LeftNotch  []string  `yaml:"left_notch"`
	RightNotch []string  `yaml:"right_notch"`
	Bar        BarConfig `yaml:"bar"`
	// Theme names the preset used until one is picked from the main_icon menu.
	Theme string `yaml:"theme"`
	// Style names the frame style used until one is picked from the main_icon menu.
	Style     string          `yaml:"style"`
	Colors    ColorOverrides  `yaml:"colors"`
	Border    BorderOverrides `yaml:"border"`
	Aerospace AerospaceConfig `yaml:"aerospace"`
	Herdr     HerdrConfig     `yaml:"herdr"`
	VPN       VPNConfig       `yaml:"vpn"`
	Popups    PopupsConfig    `yaml:"popups"`
	// Aliases maps widget names to native menu bar items ("owner,name").
	Aliases map[string]string `yaml:"aliases"`
}

// BarConfig controls the bar's window level.
type BarConfig struct {
	Topmost *sketchybar.Topmost `yaml:"topmost"`
}

// TopmostMode keeps the bar at its original level when topmost is omitted.
func (cfg BarConfig) TopmostMode() sketchybar.Topmost {
	if cfg.Topmost == nil {
		return sketchybar.TopmostOff
	}
	return *cfg.Topmost
}

func (cfg BarConfig) Validate() error {
	switch cfg.TopmostMode() {
	case sketchybar.TopmostOff, sketchybar.TopmostOn, sketchybar.TopmostWindow:
		return nil
	default:
		return fmt.Errorf("config: bar.topmost must be off, on, or window, got %q", cfg.TopmostMode())
	}
}

// PopupsConfig selects how popups are drawn.
type PopupsConfig struct {
	// Native shows supported popups as native macOS menus through the
	// Wentsketchy Menu helper, falling back to SketchyBar popups without it.
	Native bool `yaml:"native"`
}

// VPNConfig picks the VPN clients the vpn widget shows, in order.
// Leaving providers out shows every supported client.
type VPNConfig struct {
	Providers []string `yaml:"providers"`
}

type HerdrConfig struct {
	Command    string `yaml:"command"`
	MaxVisible int    `yaml:"max_visible"`
}

func (cfg HerdrConfig) VisibleLimit() int {
	if cfg.MaxVisible == 0 {
		return 6
	}
	return cfg.MaxVisible
}

// Enabled reports whether a widget occurs in any configured position, alone or inside controls.
func (cfg *Cfg) Enabled(name string) bool {
	return cfg.listed(name) || (slices.Contains(items.ControlsMembers(), name) && cfg.listed(controlsWidget))
}

const controlsWidget = "controls"

func (cfg *Cfg) listed(name string) bool {
	for _, group := range [][]string{cfg.Left, cfg.Center, cfg.Right, cfg.LeftNotch, cfg.RightNotch} {
		for _, item := range group {
			if item == name {
				return true
			}
		}
	}
	return false
}

// normalizeDateWidget merges the legacy clock and date at their first layout position.
func (cfg *Cfg) normalizeDateWidget() {
	seen := false
	for _, group := range []*[]string{&cfg.Left, &cfg.LeftNotch, &cfg.Center, &cfg.Right, &cfg.RightNotch} {
		if *group == nil {
			continue
		}
		merged := make([]string, 0, len(*group))
		for _, name := range *group {
			if name == "calendar" || name == "date" {
				if seen {
					continue
				}
				name, seen = dateWidget, true
			}
			merged = append(merged, name)
		}
		*group = merged
	}
}

// validateControls rejects widgets listed both alone and inside controls, which would add their items twice.
func (cfg *Cfg) validateControls() error {
	if !cfg.listed(controlsWidget) {
		return nil
	}
	for _, name := range items.ControlsMembers() {
		if cfg.listed(name) {
			return fmt.Errorf("config: %s is already part of controls; list one or the other", name)
		}
	}
	return nil
}

// AerospaceConfig controls optional parts of the AeroSpace widget.
type AerospaceConfig struct {
	Help *bool `yaml:"help"`
}

// HelpEnabled keeps shortcut help enabled when the setting is omitted.
func (cfg AerospaceConfig) HelpEnabled() bool {
	return cfg.Help == nil || *cfg.Help
}

func ReadYaml() (*Cfg, error) {
	var cfg Cfg

	dir, err := homedir.Get()

	if err != nil {
		//nolint:errorlint // no wrap
		return nil, fmt.Errorf("config: error getting home dir. %v", err)
	}

	yamlData, err := os.ReadFile(filepath.Join(dir, "config.yaml"))

	if err != nil {
		//nolint:errorlint // no wrap
		return nil, fmt.Errorf("config: could not read file. %v", err)
	}

	err = yaml.Unmarshal(yamlData, &cfg)

	if err != nil {
		//nolint:errorlint // no wrap
		return nil, fmt.Errorf("config: could not unmarshal cfg. %v", err)
	}

	if err := cfg.Bar.Validate(); err != nil {
		return nil, err
	}
	if err := validateTheme(cfg.Theme); err != nil {
		return nil, err
	}
	if err := validateStyle(cfg.Style); err != nil {
		return nil, err
	}
	if err := cfg.Colors.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.Border.Validate(); err != nil {
		return nil, err
	}
	if cfg.Herdr.MaxVisible < 0 {
		return nil, errors.New("config: herdr.max_visible must be positive")
	}
	for name, menuItem := range cfg.Aliases {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(menuItem) == "" {
			return nil, fmt.Errorf("config: aliases.%s must name a native menu item", name)
		}
	}
	if err := cfg.validateControls(); err != nil {
		return nil, err
	}
	cfg.normalizeDateWidget()
	return &cfg, nil
}
