package sketchybar

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/popupwatch"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/query"
)

type API interface {
	PopupVisible(ctx context.Context, name string) (bool, error)
	PopupToken(ctx context.Context, name string) (string, error)
	ItemBounds(ctx context.Context, name string) ([]popupwatch.Rect, error)
	QueryBar(ctx context.Context) (query.Bar, error)
	Run(ctx context.Context, arg []string) error
}

type realAPI struct {
	logger    *slog.Logger
	transport Transport
}

// NewAPI talks to SketchyBar through its CLI.
func NewAPI(logger *slog.Logger, command *command.Command) API {
	return NewAPIWithTransport(logger, NewCLITransport(command))
}

// NewAPIWithTransport talks to SketchyBar through the given transport.
func NewAPIWithTransport(logger *slog.Logger, transport Transport) API {
	return realAPI{logger, transport}
}

func (api realAPI) Run(ctx context.Context, arg []string) error {
	if len(arg) == 0 {
		return nil
	}
	_, err := api.transport.Apply(ctx, flattenAndFix(arg))

	return err
}

func (api realAPI) QueryBar(ctx context.Context) (query.Bar, error) {
	var bar query.Bar

	out, err := api.query(ctx, "--query", "bar")

	if err != nil {
		return bar, fmt.Errorf("sketchybar: cannot deserialize query bar. %w", err)
	}

	err = json.Unmarshal([]byte(out), &bar)

	if err != nil {
		api.logger.DebugContext(ctx, "cannot decode sketchybar --query bar response", "response_bytes", len(out), "error", err)
		return bar, fmt.Errorf("sketchybar: cannot decode query bar response (%d bytes): %w", len(out), err)
	}

	return bar, nil
}

func (api realAPI) query(ctx context.Context, arg ...string) (string, error) {
	return api.transport.Query(ctx, flattenAndFix(arg))
}

func flattenAndFix(slices ...[]string) []string {
	result := []string{}
	for _, slice := range slices {
		for i, str := range slice {
			slice[i] = strings.TrimSpace(str)
			result = append(result, slice[i])
		}
	}
	return result
}

// PopupVisible reads the visibility owned by SketchyBar, rather than caching it in callbacks.
func (api realAPI) PopupVisible(ctx context.Context, name string) (bool, error) {
	out, err := api.query(ctx, "--query", name)
	if err != nil {
		return false, err
	}
	var item struct {
		Popup struct {
			Drawing string `json:"drawing"`
		} `json:"popup"`
	}
	if err := json.Unmarshal([]byte(out), &item); err != nil {
		return false, fmt.Errorf("sketchybar: decode popup: %w", err)
	}
	return item.Popup.Drawing == "on", nil
}

// PopupToken reads a pending load's generation from the non-polling body item.
func (api realAPI) PopupToken(ctx context.Context, name string) (string, error) {
	out, err := api.query(ctx, "--query", name+".body")
	if err != nil {
		return "", err
	}
	var item struct {
		Scripting struct {
			Script string `json:"script"`
		} `json:"scripting"`
	}
	if err := json.Unmarshal([]byte(out), &item); err != nil {
		return "", fmt.Errorf("sketchybar: decode popup generation: %w", err)
	}
	return strings.TrimPrefix(item.Scripting.Script, ": "), nil
}

// ItemBounds returns real native windows, excluding inactive display placeholders.
func (api realAPI) ItemBounds(ctx context.Context, name string) ([]popupwatch.Rect, error) {
	out, err := api.query(ctx, "--query", name)
	if err != nil {
		return nil, err
	}
	return DecodeItemBounds([]byte(out))
}

// DecodeItemBounds decodes the item query shared by native and isolated bars.
func DecodeItemBounds(data []byte) ([]popupwatch.Rect, error) {
	var item struct {
		Bounds map[string]struct {
			Origin [2]float64 `json:"origin"`
			Size   [2]float64 `json:"size"`
		} `json:"bounding_rects"`
	}
	if err := json.Unmarshal(data, &item); err != nil {
		return nil, fmt.Errorf("sketchybar: decode item bounds: %w", err)
	}
	var result []popupwatch.Rect
	for _, bounds := range item.Bounds {
		if bounds.Size[0] <= 0 || bounds.Size[1] <= 1 || bounds.Origin == [2]float64{-9999, -9999} {
			continue
		}
		result = append(result, popupwatch.Rect{X: bounds.Origin[0], Y: bounds.Origin[1],
			Width: bounds.Size[0], Height: bounds.Size[1]})
	}
	return result, nil
}
