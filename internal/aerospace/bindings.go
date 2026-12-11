package aerospace

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

// Binding describes a shortcut in AeroSpace's currently loaded configuration.
type Binding struct {
	Mode     string
	Shortcut string
	Command  string
}

func (api realAPI) Bindings(ctx context.Context) ([]Binding, error) {
	output, err := api.run(ctx, "config", "--get", "mode", "--json")
	if err != nil {
		return nil, fmt.Errorf("aerospace: query bindings: %w", err)
	}
	var modes map[string]struct {
		Binding map[string]string `json:"binding"`
	}
	if err := json.Unmarshal([]byte(output), &modes); err != nil {
		return nil, fmt.Errorf("aerospace: decode bindings: %w", err)
	}
	bindings := make([]Binding, 0)
	for mode, config := range modes {
		for shortcut, command := range config.Binding {
			bindings = append(bindings, Binding{Mode: mode, Shortcut: shortcut, Command: command})
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		left, right := bindings[i], bindings[j]
		if left.Mode != right.Mode {
			if left.Mode == "main" {
				return true
			}
			if right.Mode == "main" {
				return false
			}
			return left.Mode < right.Mode
		}
		return left.Shortcut < right.Shortcut
	})
	return bindings, nil
}

func (data *Data) Bindings(ctx context.Context) ([]Binding, error) {
	return data.api.Bindings(ctx)
}
