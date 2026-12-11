package items

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

// The optional app owns Location authorization. Routine callbacks never request
// permissions, inspect saved networks, or guess the current SSID from history.
func (item WiFiItem) readNetworkName(ctx context.Context, device string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	bundle := filepath.Join(home, "Applications", "Wentsketchy Wi-Fi.app")
	dir, err := os.MkdirTemp("", "wentsketchy-wifi-name-")
	if err != nil {
		return ""
	}
	defer func() { _ = os.RemoveAll(dir) }()
	response := filepath.Join(dir, "response.json")
	// Location authorization belongs to the LaunchServices app identity. Spawning
	// its binary directly as a shell child can report an undetermined grant.
	_, err = item.command.Run(ctx, "/usr/bin/open", "-n", "-g", "-j", "-W", bundle,
		"--args", "--query", device, response)
	if err != nil {
		item.logger.DebugContext(ctx, "wifi: network name helper unavailable", "error", err)
		return ""
	}
	out, err := os.ReadFile(response)
	if err != nil {
		item.logger.DebugContext(ctx, "wifi: network name response unavailable", "error", err)
		return ""
	}
	var result struct {
		SSID   string `json:"ssid"`
		Access string `json:"access"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		item.logger.DebugContext(ctx, "wifi: invalid network name response", "error", err)
		return ""
	}
	if result.SSID == "" {
		item.logger.DebugContext(ctx, "wifi: network name not available", "location_access", result.Access)
	}
	if result.SSID == "<redacted>" {
		return ""
	}
	return result.SSID
}
