package items

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// vpnProvider describes one VPN client: how to read its tunnel and open its menu.
type vpnProvider struct {
	key     string // CLI argument and item suffix.
	title   string // Human name for errors.
	app     string // Application bundle shown as the icon and opened as a fallback.
	process string // Process that owns the menu bar status item.
}

const globalProtect = "GlobalProtect"

func vpnProviders() []vpnProvider {
	return []vpnProvider{
		{key: "globalprotect", title: globalProtect, app: globalProtect, process: globalProtect},
		{key: "forti", title: "FortiClient", app: "FortiClient", process: "FortiTray"},
	}
}

func findVPNProvider(providers []vpnProvider, key string) (vpnProvider, bool) {
	for _, provider := range providers {
		if provider.key == key {
			return provider, true
		}
	}
	return vpnProvider{}, false
}

// selectVPNProviders resolves configured provider keys, keeping their order.
func selectVPNProviders(keys []string) ([]vpnProvider, error) {
	if len(keys) == 0 {
		return vpnProviders(), nil
	}
	known := make([]string, 0, len(vpnProviders()))
	for _, provider := range vpnProviders() {
		known = append(known, provider.key)
	}
	selected := make([]vpnProvider, 0, len(keys))
	for _, key := range keys {
		provider, found := findVPNProvider(vpnProviders(), key)
		if !found {
			return nil, fmt.Errorf("vpn: unknown provider %q in vpn.providers; expected one of %s",
				key, strings.Join(known, ", "))
		}
		if _, duplicate := findVPNProvider(selected, key); duplicate {
			return nil, fmt.Errorf("vpn: provider %q is listed twice in vpn.providers", key)
		}
		selected = append(selected, provider)
	}
	return selected, nil
}

func (item VPNItem) enabled(key string) bool {
	_, found := findVPNProvider(item.providers, key)
	return found
}

type vpnState int

const (
	vpnAbsent vpnState = iota // Client not installed: hide its icon.
	vpnDisconnected
	vpnConnected
)

type vpnReading map[string]vpnState

const globalProtectStateKey = "State:/Network/Service/gpd.pan/IPv4"
const fortiServiceBundle = "com.fortinet.forticlient"

// read asks the system configuration store, which needs no permissions.
// GlobalProtect publishes its tunnel as the gpd.pan service only while connected;
// FortiClient registers a Network Extension VPN service with a status.
func (item VPNItem) read(ctx context.Context) (vpnReading, error) {
	ctx, cancel := context.WithTimeout(ctx, collectionTimeout)
	defer cancel()
	reading := vpnReading{}
	var errs []error

	if item.enabled("globalprotect") && item.installed(globalProtect) {
		output, err := item.command.Run(ctx, "/bin/sh", "-c",
			"printf 'show "+globalProtectStateKey+"\\n' | /usr/sbin/scutil")
		if err != nil {
			errs = append(errs, fmt.Errorf("vpn: read GlobalProtect: %w", err))
		} else {
			reading["globalprotect"] = parseGlobalProtect(output)
		}
	}

	if item.enabled("forti") {
		output, err := item.command.Run(ctx, "/usr/sbin/scutil", "--nc", "list")
		if err != nil {
			errs = append(errs, fmt.Errorf("vpn: list network services: %w", err))
		} else {
			reading["forti"] = parseFortiService(output)
		}
	}
	return reading, errors.Join(errs...)
}

func defaultAppInstalled(app string) bool {
	_, err := os.Stat("/Applications/" + app + ".app")
	return err == nil
}

func parseGlobalProtect(output string) vpnState {
	if strings.Contains(output, "Addresses") {
		return vpnConnected
	}
	return vpnDisconnected
}

// parseFortiService reads `scutil --nc list` lines such as
// `* (Connected) UUID VPN (com.fortinet.forticlient.macos.vpn) "VPN" [...]`.
func parseFortiService(output string) vpnState {
	state := vpnAbsent
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "("+fortiServiceBundle) {
			continue
		}
		open, end := strings.Index(line, "("), strings.Index(line, ")")
		if open < 0 || end < open {
			continue
		}
		if strings.TrimSpace(line[open+1:end]) == "Connected" {
			return vpnConnected
		}
		state = vpnDisconnected
	}
	return state
}

// NativeMenu presses the client's menu bar icon. Where macOS hides third-party
// status items from Accessibility, it opens the client instead, which shows its
// own status window.
func (item VPNItem) NativeMenu(ctx context.Context, key string) error {
	provider, found := findVPNProvider(item.providers, key)
	if !found {
		return fmt.Errorf("vpn: unknown provider %q", key)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	_, pressErr := item.command.Run(ctx, "/usr/bin/osascript", "-e", vpnMenuScript(provider.process))
	if pressErr == nil {
		return nil
	}
	item.logger.DebugContext(ctx, "vpn: status item unavailable, opening app", "provider", key, "error", pressErr)
	if _, err := item.command.Run(ctx, "/usr/bin/open", "-a", provider.app); err != nil {
		return fmt.Errorf("vpn: open %s: %w", provider.title, errors.Join(pressErr, err))
	}
	return nil
}

func vpnMenuScript(process string) string {
	return `tell application "System Events" to tell application process "` + process + `"
    click menu bar item 1 of menu bar 2
end tell`
}
