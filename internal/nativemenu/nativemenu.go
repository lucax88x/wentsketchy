// Package nativemenu talks to the Wentsketchy Menu helper, which shows popups
// as native macOS menus instead of SketchyBar popup items.
package nativemenu

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/internal/popupwatch"
)

// replyWait bounds a request; the helper replies before it starts tracking.
const replyWait = time.Second

// Item is one menu row. Command is a trusted shell command, as for click_script.
type Item struct {
	Title     string `json:"title,omitempty"`
	Subtitle  string `json:"subtitle,omitempty"`
	Command   string `json:"command,omitempty"`
	Checked   bool   `json:"checked,omitempty"`
	Header    bool   `json:"header,omitempty"`
	Separator bool   `json:"separator,omitempty"`
	// Disabled greys a row out; a row without a command is legible but inert.
	Disabled  bool `json:"disabled,omitempty"`
	Monospace bool `json:"monospace,omitempty"`
	// Calendar shows the system month view, which marks today.
	Calendar bool `json:"calendar,omitempty"`
	// Items opens a submenu from this row.
	Items []Item `json:"items,omitempty"`
}

// Refresh makes the helper run Command every IntervalMs while the menu is open.
// The command prints the full []Item as JSON, which replaces the rows in place.
type Refresh struct {
	Command    string `json:"command"`
	IntervalMs int    `json:"interval_ms"`
}

// Menu is one request. Anchor is the clicked item's frame in global display
// coordinates (origin at the top left of the main display), as SketchyBar reports it.
type Menu struct {
	Host    string          `json:"host"`
	Anchor  popupwatch.Rect `json:"anchor"`
	Bottom  bool            `json:"bottom,omitempty"`
	Items   []Item          `json:"items"`
	Refresh *Refresh        `json:"refresh,omitempty"`
}

// SocketPath is private to the user and scoped to one SketchyBar instance.
func SocketPath(scope string) string {
	key := sha256.Sum256([]byte(scope))
	return filepath.Join("/tmp", fmt.Sprintf("wentsketchy-menu-%d", os.Getuid()), fmt.Sprintf("%x.sock", key[:8]))
}

// HelperPath is where scripts/build-menu-helper.sh --install puts the helper.
func HelperPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Applications", "Wentsketchy Menu.app", "Contents", "MacOS", "wentsketchy-menu"), nil
}

// Available reports whether a helper listens for this scope.
func Available(scope string) bool {
	state, err := os.Lstat(SocketPath(scope))
	return err == nil && state.Mode()&os.ModeSocket != 0
}

// Prepare creates the private socket directory and removes a stale socket.
// The caller holds the start lock, so no live helper owns the old path.
func Prepare(scope string) (string, error) {
	path := SocketPath(scope)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	state, err := os.Lstat(dir)
	if err != nil || !state.IsDir() || state.Mode().Perm()&0077 != 0 {
		return "", fmt.Errorf("native menu needs a private directory: %s", dir)
	}
	if err := Remove(path); err != nil {
		return "", err
	}
	return path, nil
}

// Remove deletes a socket left behind, and nothing else.
func Remove(path string) error {
	state, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if state.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("native menu path is not a socket: %s", path)
	}
	return os.Remove(path)
}

// Show asks the helper to open a menu and waits for its acknowledgement.
func Show(ctx context.Context, scope string, menu Menu) error {
	data, err := json.Marshal(menu)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, replyWait)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", SocketPath(scope))
	if err != nil {
		return err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
	}
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return err
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Errorf("native menu: no reply: %w", err)
	}
	if reply = strings.TrimSpace(reply); reply != "ok" {
		return fmt.Errorf("native menu: %s", reply)
	}
	return nil
}

// Anchor picks the item frame under the pointer, so a bar shown on several
// displays opens the menu where it was clicked.
func Anchor(bounds []popupwatch.Rect, pointer popupwatch.Point, available bool) (popupwatch.Rect, bool) {
	if len(bounds) == 0 {
		return popupwatch.Rect{}, false
	}
	if available {
		for _, rect := range bounds {
			if rect.Contains(pointer) {
				return rect, true
			}
		}
	}
	return bounds[0], true
}
