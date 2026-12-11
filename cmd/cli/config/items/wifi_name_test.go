//nolint:testpackage // Inject the optional helper without invoking desktop services.
package items

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

func TestUnitWiFiNameHelperResponses(t *testing.T) {
	for _, test := range []struct {
		name, output, ssid string
		err                error
	}{
		{"authorized", `{"ssid":"café \"guest\"","access":"authorized"}`, `café "guest"`, nil},
		{"name", `{"ssid":"café guest","access":"authorized"}`, "café guest", nil},
		{"denied", `{"ssid":"","access":"denied"}`, "", nil},
		{"redacted", `{"ssid":"<redacted>"}`, "", nil},
		{"malformed", "not JSON", "", nil},
		{"missing", "", "", errors.New("helper not installed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			item := NewWiFiItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
				_ context.Context, name string, argv ...string,
			) (string, error) {
				require.Equal(t, "/usr/bin/open", name)
				require.Equal(t, []string{"-n", "-g", "-j", "-W"}, argv[:4])
				require.True(t, strings.HasSuffix(argv[4], "/Applications/Wentsketchy Wi-Fi.app"))
				require.Equal(t, []string{"--args", "--query", "en7"}, argv[5:8])
				if test.err != nil {
					return "", test.err
				}
				require.NoError(t, os.WriteFile(argv[8], []byte(test.output), 0600))
				return "", nil
			}))
			require.Equal(t, test.ssid, item.readNetworkName(t.Context(), "en7"))
		})
	}
}

func TestUnitWiFiNameHelperCancellation(t *testing.T) {
	item := NewWiFiItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		ctx context.Context, _ string, _ ...string,
	) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	require.Empty(t, item.readNetworkName(ctx, "en7"))
	require.Less(t, time.Since(start), time.Second)
}
