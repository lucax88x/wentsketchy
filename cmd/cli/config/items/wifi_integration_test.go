//go:build darwin && nativeintegration

package items_test

import (
	"context"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/items"
	"github.com/lucax88x/wentsketchy/internal/command"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestIntegrationWiFiCollectionDeadline(t *testing.T) {
	testutils.RequireNativeSession(t)
	logger := testutils.CreateTestLogger()
	item := items.NewWiFiItem(logger, command.NewCommand(logger))
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	batches, err := item.Update(ctx, nil, "right", &args.In{Name: "wifi", Event: "routine"})
	require.NoError(t, err)
	require.NotContains(t, items.Flatten(batches...), "label=N/A")
}
