//nolint:testpackage // Exercise scutil parsing, emitted batches and menu fallbacks.
package items

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lucax88x/wentsketchy/cmd/cli/config/args"
	"github.com/lucax88x/wentsketchy/cmd/cli/config/settings/colors"
	"github.com/lucax88x/wentsketchy/internal/sketchybar"
	"github.com/lucax88x/wentsketchy/internal/sketchybar/events"
	"github.com/lucax88x/wentsketchy/internal/testutils"
	"github.com/stretchr/testify/require"
)

const gpConnected = `<dictionary> {
  Addresses : <array> {
    0 : 10.85.64.84
  }
  InterfaceName : utun0
}`

const fortiList = `Available network connection services in the current set (*=enabled):
* (Disconnected)   F582 VPN (io.tailscale.ipn.macos) "Tailscale" [VPN:io.tailscale.ipn.macos]
* (%s)   2425 VPN (com.fortinet.forticlient.macos.vpn) "VPN" [VPN:com.fortinet.forticlient.macos.vpn]
`

func TestUnitVPNParsing(t *testing.T) {
	require.Equal(t, vpnConnected, parseGlobalProtect(gpConnected))
	require.Equal(t, vpnDisconnected, parseGlobalProtect("  No such key\n"))
	require.Equal(t, vpnConnected, parseFortiService(strings.Replace(fortiList, "%s", "Connected", 1)))
	require.Equal(t, vpnDisconnected, parseFortiService(strings.Replace(fortiList, "%s", "Connecting", 1)))
	require.Equal(t, vpnAbsent, parseFortiService("Available network connection services\n"))
}

type vpnFixture struct {
	gp, forti string
	gpApp     bool
	providers []string
	calls     [][]string
}

func (fixture *vpnFixture) item(t *testing.T) VPNItem {
	t.Helper()
	item, err := NewVPNItem(testutils.CreateTestLogger(), widgetRunnerFunc(func(
		_ context.Context, name string, argv ...string,
	) (string, error) {
		fixture.calls = append(fixture.calls, append([]string{name}, argv...))
		switch name {
		case "/bin/sh":
			return fixture.gp, nil
		case "/usr/sbin/scutil":
			if fixture.forti == "error" {
				return "", errors.New("scutil failed")
			}
			return fixture.forti, nil
		case "/usr/bin/osascript":
			return "", errors.New("no extras menu bar")
		case "/usr/bin/open":
			return "", nil
		}
		t.Fatalf("unexpected command %s %v", name, argv)
		return "", nil
	}), fixture.providers)
	require.NoError(t, err)
	item.installed = func(app string) bool { return app == "GlobalProtect" && fixture.gpApp }
	return item
}

func TestUnitVPNInitAddsOneIconPerProvider(t *testing.T) {
	fixture := &vpnFixture{}
	batches, err := fixture.item(t).Init(t.Context(), sketchybar.PositionRight, Batches{})
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--add item vpn.globalprotect right")
	require.Contains(t, flat, "--add item vpn.forti right")
	require.Contains(t, flat, "icon.background.image=app.GlobalProtect")
	require.Contains(t, flat, "icon.background.image=app.FortiClient")
	require.Contains(t, flat, "vpn-menu' 'globalprotect'")
	require.Contains(t, flat, "vpn-menu' 'forti'")
	require.Contains(t, flat, "--add bracket vpn.bracket vpn.forti vpn.globalprotect")
	require.Less(t, strings.Index(flat, "--add item vpn.forti"), strings.Index(flat, "--add item vpn.globalprotect"),
		"right-side items are added right to left so GlobalProtect is drawn first")
}

func TestUnitVPNUpdateRendersStates(t *testing.T) {
	fixture := &vpnFixture{gp: gpConnected, forti: strings.Replace(fortiList, "%s", "Disconnected", 1), gpApp: true}
	item := fixture.item(t)
	batches, err := item.Update(t.Context(), Batches{}, sketchybar.PositionRight,
		&args.In{Name: "vpn.forti", Event: events.Routine})
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--set vpn.globalprotect label=● drawing=on label.color="+colors.Green)
	require.Contains(t, flat, "--set vpn.forti label=● drawing=on label.color=0x66")
	require.Contains(t, flat, "vpn.globalprotect label=● drawing=on label.color="+colors.Green+
		" icon.background.image.padding_left=6 label.padding_right=3", "the first icon carries the leading inset")
	require.Contains(t, flat, "icon.background.image.padding_left=3 label.padding_right=7",
		"the last dot carries the trailing inset")
	require.Contains(t, flat, "--set vpn.spacer drawing=on")

	ignored, err := item.Update(t.Context(), Batches{}, sketchybar.PositionRight, &args.In{Name: "wifi", Event: events.Routine})
	require.NoError(t, err)
	require.Empty(t, ignored)
}

func TestUnitVPNUpdateHidesMissingClients(t *testing.T) {
	fixture := &vpnFixture{forti: "Available network connection services\n"}
	batches, err := fixture.item(t).Update(t.Context(), Batches{}, sketchybar.PositionRight,
		&args.In{Name: "vpn.forti", Event: events.Forced})
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--set vpn.globalprotect label=● drawing=off")
	require.Contains(t, flat, "--set vpn.forti label=● drawing=off")
	require.Contains(t, flat, "--set vpn.spacer drawing=off")
	for _, call := range fixture.calls {
		require.NotEqual(t, "/bin/sh", call[0], "GlobalProtect is not probed when not installed")
	}
}

func TestUnitVPNUpdateDimsOnReadFailure(t *testing.T) {
	fixture := &vpnFixture{gp: gpConnected, forti: "error", gpApp: true}
	batches, err := fixture.item(t).Update(t.Context(), Batches{}, sketchybar.PositionRight,
		&args.In{Name: "vpn.forti", Event: events.Routine})
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--set vpn.globalprotect label=● drawing=on label.color="+colors.Green)
	require.Contains(t, flat, "--set vpn.forti label=● drawing=off", "an unknown Forti service stays hidden")
}

func TestUnitVPNNativeMenuFallsBackToApp(t *testing.T) {
	fixture := &vpnFixture{}
	item := fixture.item(t)
	require.NoError(t, item.NativeMenu(t.Context(), "forti"))
	require.Equal(t, "/usr/bin/osascript", fixture.calls[0][0])
	require.Contains(t, fixture.calls[0][2], `application process "FortiTray"`)
	require.Equal(t, []string{"/usr/bin/open", "-a", "FortiClient"}, fixture.calls[1])

	require.Error(t, item.NativeMenu(t.Context(), "openvpn"))
}

func TestUnitVPNSingleVisibleClientGetsBothInsets(t *testing.T) {
	fixture := &vpnFixture{gp: gpConnected, forti: "Available network connection services\n", gpApp: true}
	batches, err := fixture.item(t).Update(t.Context(), Batches{}, sketchybar.PositionRight,
		&args.In{Name: "vpn.globalprotect", Event: events.Routine})
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--set vpn.globalprotect label=● drawing=on label.color="+colors.Green+
		" icon.background.image.padding_left=6 label.padding_right=7")
}

func TestUnitVPNConfiguredProviders(t *testing.T) {
	fixture := &vpnFixture{gp: gpConnected, gpApp: true, providers: []string{"globalprotect"}}
	item := fixture.item(t)
	batches, err := item.Init(t.Context(), sketchybar.PositionRight, Batches{})
	require.NoError(t, err)
	flat := strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--add item vpn.globalprotect right")
	require.NotContains(t, flat, "vpn.forti")
	require.Contains(t, flat, "--add bracket vpn.bracket vpn.globalprotect")

	batches, err = item.Update(t.Context(), Batches{}, sketchybar.PositionRight,
		&args.In{Name: "vpn.globalprotect", Event: events.Routine})
	require.NoError(t, err)
	flat = strings.Join(Flatten(batches...), " ")
	require.Contains(t, flat, "--set vpn.globalprotect label=● drawing=on label.color="+colors.Green+
		" icon.background.image.padding_left=6 label.padding_right=7")
	require.NotContains(t, flat, "vpn.forti")
	for _, call := range fixture.calls {
		require.NotEqual(t, "/usr/sbin/scutil", call[0], "FortiClient is not probed when not configured")
	}
	require.Error(t, item.NativeMenu(t.Context(), "forti"), "an unconfigured client has no menu")

	ordered := &vpnFixture{providers: []string{"forti", "globalprotect"}}
	batches, err = ordered.item(t).Init(t.Context(), sketchybar.PositionLeft, Batches{})
	require.NoError(t, err)
	flat = strings.Join(Flatten(batches...), " ")
	require.Less(t, strings.Index(flat, "--add item vpn.forti"), strings.Index(flat, "--add item vpn.globalprotect"),
		"configured order is the visual order")

	for _, keys := range [][]string{{"openvpn"}, {"forti", "forti"}} {
		_, err := NewVPNItem(testutils.CreateTestLogger(), widgetRunnerFunc(nil), keys)
		require.Error(t, err, keys)
	}
}
