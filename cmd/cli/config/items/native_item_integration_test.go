//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// callbackBar lets fresh callback processes in the native server run the
// test's command instead of this test binary.
type callbackBar struct {
	namedHerdrBar
	testExecutable, callback string
}

func (bar callbackBar) Run(ctx context.Context, argv []string) error {
	argv = append([]string(nil), argv...)
	for index, arg := range argv {
		if strings.HasPrefix(arg, "script=") || strings.HasPrefix(arg, "click_script=") {
			argv[index] = strings.ReplaceAll(arg, shellQuote(bar.testExecutable), bar.callback)
		}
	}
	return bar.namedHerdrBar.Run(ctx, argv)
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }

// nativeItem is the part of `sketchybar --query <item>` the tests read.
type nativeItem struct {
	Geometry struct {
		Drawing    string `json:"drawing"`
		YOffset    int    `json:"y_offset"`
		Width      int    `json:"width"`
		Background struct {
			Drawing string `json:"drawing"`
		} `json:"background"`
	} `json:"geometry"`
	Icon struct {
		Value string `json:"value"`
		Font  string `json:"font"`
	} `json:"icon"`
	Label struct {
		Drawing string `json:"drawing"`
		Value   string `json:"value"`
		Font    string `json:"font"`
	} `json:"label"`
	Bounds map[string]struct {
		Origin [2]float64 `json:"origin"`
		Size   [2]float64 `json:"size"`
	} `json:"bounding_rects"`
}

func readNativeItem(ctx context.Context, t *testing.T, bar namedHerdrBar, name string) nativeItem {
	t.Helper()
	out, err := bar.output(ctx, "--query", name)
	require.NoError(t, err)
	var item nativeItem
	require.NoError(t, json.Unmarshal(out, &item))
	return item
}
