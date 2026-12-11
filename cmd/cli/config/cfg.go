package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lucax88x/wentsketchy/internal/homedir"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"gopkg.in/yaml.v2"
)

type Cfg struct {
	Left       []string        `yaml:"left"`
	Center     []string        `yaml:"center"`
	Right      []string        `yaml:"right"`
	LeftNotch  []string        `yaml:"left_notch"`
	RightNotch []string        `yaml:"right_notch"`
	Bar        BarConfig       `yaml:"bar"`
	Colors     ColorOverrides  `yaml:"colors"`
	Border     BorderOverrides `yaml:"border"`
	Aerospace  AerospaceConfig `yaml:"aerospace"`
	Herdr      HerdrConfig     `yaml:"herdr"`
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

// Enabled reports whether a widget occurs in any configured position.
func (cfg *Cfg) Enabled(name string) bool {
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
				name, seen = "date", true
			}
			merged = append(merged, name)
		}
		*group = merged
	}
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
	if err := cfg.Colors.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.Border.Validate(); err != nil {
		return nil, err
	}
	if cfg.Herdr.MaxVisible < 0 {
		return nil, errors.New("config: herdr.max_visible must be positive")
	}
	cfg.normalizeDateWidget()
	return &cfg, nil
}
