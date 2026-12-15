//nolint:testpackage // Shared in-memory bars for widget and menu tests.
package items

import (
	"context"
	"fmt"
	"strings"

	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
)

// itemsTestBar records item properties set through Run.
type itemsTestBar struct {
	sketchybar.API
	props map[string]map[string]string
}

// MenuScope keeps each test's menu helper socket separate.
func (bar *itemsTestBar) MenuScope() string { return fmt.Sprintf("unit:%p", bar) }

func (*itemsTestBar) ItemBounds(context.Context, string) ([]popupwatch.Rect, error) {
	return nil, nil
}

func (bar *itemsTestBar) QueryBar(context.Context) (query.Bar, error) {
	var names []string
	for name := range bar.props {
		names = append(names, name)
	}
	return query.Bar{Items: names}, nil
}

func (bar *itemsTestBar) Run(_ context.Context, argv []string) error {
	for index := 0; index < len(argv); {
		if argv[index] == "--add" {
			name := argv[index+2]
			if bar.props[name] != nil {
				return fmt.Errorf("duplicate item: %s", name)
			}
			bar.props[name] = make(map[string]string)
			index += 4
			continue
		}
		if argv[index] != "--set" {
			return fmt.Errorf("unexpected command: %s", argv[index])
		}
		name := argv[index+1]
		if bar.props[name] == nil {
			bar.props[name] = make(map[string]string)
		}
		index += 2
		for index < len(argv) && !strings.HasPrefix(argv[index], "--") {
			key, value, ok := strings.Cut(argv[index], "=")
			if !ok {
				return fmt.Errorf("invalid property: %s", argv[index])
			}
			bar.props[name][key] = value
			index++
		}
	}
	return nil
}

// menuTestBar adds item frames, so a menu can anchor on the clicked segment.
type menuTestBar struct {
	*itemsTestBar
	bounds map[string][]popupwatch.Rect
}

func (bar *menuTestBar) ItemBounds(_ context.Context, name string) ([]popupwatch.Rect, error) {
	return append([]popupwatch.Rect(nil), bar.bounds[name]...), nil
}
