package popupwatch

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// SocketPath keeps each SketchyBar configuration's notifications separate.
// /tmp keeps macOS Unix socket paths below its short sockaddr_un limit.
func SocketPath(scope string) string {
	key := sha256.Sum256([]byte(scope))
	return filepath.Join("/tmp", fmt.Sprintf("wentsketchy-popup-%d", os.Getuid()), fmt.Sprintf("%x.sock", key[:8]))
}

func Available(scope string) bool {
	state, err := os.Lstat(SocketPath(scope))
	return err == nil && state.Mode()&os.ModeSocket != 0
}

func Notify(ctx context.Context, scope string, entry Entry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unixgram", SocketPath(scope))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		return err
	}
	_, err = conn.Write(data)
	return err
}

func prepareSocket(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	dirState, err := os.Lstat(dir)
	if err != nil || !dirState.IsDir() || dirState.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("popup watcher needs a private directory: %s", dir)
	}
	if state, err := os.Lstat(path); err == nil {
		if state.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("popup watcher path is not a socket: %s", path)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Listen is owned by the start process's lifetime. The caller holds the start
// lock, so a previous owner's stale socket can be replaced safely.
func Listen(ctx context.Context, scope string, events chan<- Entry) error {
	path := SocketPath(scope)
	if err := prepareSocket(path); err != nil {
		return err
	}
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer conn.Close()
	defer os.Remove(path)
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	data := make([]byte, 8192)
	for {
		n, _, err := conn.ReadFromUnix(data)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		var entry Entry
		if json.Unmarshal(data[:n], &entry) != nil || entry.Host == "" || entry.Width <= 0 || entry.Width > 4096 {
			continue
		}
		select {
		case events <- entry:
		case <-ctx.Done():
			return nil
		}
	}
}
