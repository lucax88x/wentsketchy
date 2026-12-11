package config

import (
	"fmt"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings"
)

// BorderOverrides controls the geometry of widget and popup frames.
type BorderOverrides struct {
	Width  *int `yaml:"width"`
	Radius *int `yaml:"radius"`
}

// UnmarshalYAML rejects fractional values rather than letting YAML truncate them to integers.
func (b *BorderOverrides) UnmarshalYAML(unmarshal func(any) error) error {
	var raw struct {
		Width  any `yaml:"width"`
		Radius any `yaml:"radius"`
	}
	if err := unmarshal(&raw); err != nil {
		return err
	}
	*b = BorderOverrides{}
	for _, field := range []struct {
		name   string
		value  any
		target **int
	}{
		{"width", raw.Width, &b.Width},
		{"radius", raw.Radius, &b.Radius},
	} {
		if field.value == nil {
			continue
		}
		value, ok := field.value.(int)
		if !ok {
			return fmt.Errorf("config: border.%s must be an integer, got %v", field.name, field.value)
		}
		*field.target = &value
	}
	return nil
}

func (b BorderOverrides) Validate() error {
	for _, field := range []struct {
		name  string
		value *int
	}{
		{"width", b.Width},
		{"radius", b.Radius},
	} {
		if field.value != nil && *field.value < 0 {
			return fmt.Errorf("config: border.%s must be non-negative, got %d", field.name, *field.value)
		}
	}
	return nil
}

// Apply returns settings with only the configured border geometry replaced.
func (b BorderOverrides) Apply(base settings.Settings) settings.Settings {
	if b.Width != nil {
		base.ItemBorderWidth = b.Width
	}
	if b.Radius != nil {
		base.ItemRadius = b.Radius
	}
	return base
}
