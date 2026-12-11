package herdr

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

type Change struct {
	Snapshot bool
	Agents   []Agent
	Err      error
}

// DecodeChange accepts hc's initial snapshot and subsequent JSON-RPC notifications.
func DecodeChange(line []byte) (Change, bool, error) {
	var envelope struct {
		Terminals *[]Terminal     `json:"terminals"`
		Method    string          `json:"method"`
		Params    json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &envelope); err != nil {
		return Change{}, false, fmt.Errorf("herdr event: %w", err)
	}
	if envelope.Method == "missed" {
		return DecodeChange(envelope.Params)
	}
	if envelope.Terminals != nil {
		agents := make([]Agent, 0)
		for _, terminal := range *envelope.Terminals {
			if terminal.State == "live" && terminal.Status != nil && terminal.Address != "" {
				agents = append(agents, terminal.Agent())
			}
		}
		Sort(agents)
		return Change{Snapshot: true, Agents: agents}, true, nil
	}
	if envelope.Method == "event" {
		var params struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(envelope.Params, &params); err != nil {
			return Change{}, false, fmt.Errorf("herdr event params: %w", err)
		}
		switch params.Type {
		case "title", "size", "doc":
			return Change{}, false, nil
		default:
			return Change{}, true, nil
		}
	}
	if envelope.Method == "heartbeat" {
		return Change{}, false, nil
	}
	return Change{}, false, errors.New("herdr: unrecognized event envelope")
}

// Watch owns exactly one child at a time and waits for it before reconnecting.
func (c *Core) Watch(ctx context.Context, changes chan<- Change) {
	delay := time.Second
	for ctx.Err() == nil {
		healthy, err := c.watchOnce(ctx, changes)
		if ctx.Err() != nil {
			return
		}
		if !sendChange(ctx, changes, Change{Err: err}) {
			return
		}
		if healthy {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (c *Core) watchOnce(ctx context.Context, changes chan<- Change) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watchdog := time.AfterFunc(5*time.Second, cancel)
	defer watchdog.Stop()
	//nolint:gosec // The configured executable receives fixed arguments, without a shell.
	cmd := exec.CommandContext(ctx, c.command, "events", "--json")
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return false, fmt.Errorf("herdr event pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = out.Close()
		return false, fmt.Errorf("herdr events start: %w", err)
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	healthy := false
	for scanner.Scan() {
		change, relevant, decodeErr := DecodeChange(scanner.Bytes())
		if decodeErr != nil {
			err = decodeErr
			break
		}
		if !healthy && !change.Snapshot {
			err = errors.New("herdr events: expected initial snapshot")
			break
		}
		healthy = true
		watchdog.Reset(45 * time.Second) // Core sends heartbeats every fifteen seconds.
		if relevant && !sendChange(ctx, changes, change) {
			break
		}
	}
	cancel()
	_ = out.Close()
	waitErr := cmd.Wait()
	if err == nil {
		err = scanner.Err()
	}
	if err == nil {
		err = waitErr
	}
	if err == nil {
		err = errors.New("herdr event stream ended")
	}
	return healthy, err
}

func sendChange(ctx context.Context, changes chan<- Change, change Change) bool {
	select {
	case changes <- change:
		return true
	case <-ctx.Done():
		return false
	}
}
