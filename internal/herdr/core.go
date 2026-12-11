// Package herdr reads the Herdr Core CLI without controlling its agents.
package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"
)

// Agent is the status-bearing subset of a live Core terminal.
type Agent struct {
	Address string
	App     string
	Where   string
	Cwd     string
	Status  string
}

type Status struct {
	App      string `json:"app"`
	State    string `json:"state"`
	Title    string `json:"title"`
	Msg      string `json:"msg"`
	Kind     string `json:"kind"`
	Progress *int   `json:"progress"`
}

type Terminal struct {
	Address    string            `json:"address"`
	State      string            `json:"state"`
	Name       string            `json:"name"`
	Title      string            `json:"title"`
	Cwd        string            `json:"cwd"`
	Labels     map[string]string `json:"labels"`
	Status     *Status           `json:"status"`
	Foreground *Foreground       `json:"foreground"`
}

type Foreground struct {
	Name string `json:"name"`
	Cwd  string `json:"cwd"`
}

// API permits widget tests without a running Core.
type API interface {
	List(context.Context) ([]Agent, error)
	Get(context.Context, string) (Terminal, error)
	Watch(context.Context, chan<- Change)
}

type Core struct {
	command string
}

func New(command string) *Core {
	if command == "" {
		command = "hc"
	}
	return &Core{command: command}
}

func (c *Core) output(ctx context.Context, argv ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	//nolint:gosec // The user selects an executable; arguments go directly to it without a shell.
	cmd := exec.CommandContext(ctx, c.command, argv...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("herdr %s: %w", argv[0], err)
	}
	return out, nil
}

func (c *Core) List(ctx context.Context) ([]Agent, error) {
	out, err := c.output(ctx, "ls", "--json")
	if err != nil {
		return nil, err
	}
	var list struct {
		Terminals *[]struct {
			Address string  `json:"address"`
			Agent   string  `json:"agent"`
			Where   string  `json:"where"`
			Cwd     string  `json:"cwd"`
			State   string  `json:"state"`
			Status  *string `json:"status"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("herdr list: %w", err)
	}
	if list.Terminals == nil {
		return nil, errors.New("herdr list: missing terminals")
	}
	agents := make([]Agent, 0)
	for _, terminal := range *list.Terminals {
		if terminal.State == "live" && terminal.Status != nil && terminal.Address != "" {
			agents = append(agents, Agent{terminal.Address, terminal.Agent, terminal.Where, terminal.Cwd, *terminal.Status})
		}
	}
	Sort(agents)
	return agents, nil
}

func (c *Core) Get(ctx context.Context, address string) (Terminal, error) {
	out, err := c.output(ctx, "get", "--json", "--", address)
	if err != nil {
		return Terminal{}, err
	}
	var terminal Terminal
	if err := json.Unmarshal(out, &terminal); err != nil {
		return terminal, fmt.Errorf("herdr terminal: %w", err)
	}
	if terminal.Address != address {
		return terminal, fmt.Errorf("herdr terminal: unexpected address %q", terminal.Address)
	}
	return terminal, nil
}

func (t Terminal) Agent() Agent {
	a := Agent{Address: t.Address, Where: t.Labels["where"], Cwd: t.Cwd}
	if t.Status != nil {
		a.App, a.Status = t.Status.App, t.Status.State
	}
	if t.Foreground != nil {
		if t.Foreground.Cwd != "" {
			a.Cwd = t.Foreground.Cwd
		}
		if a.App == "" {
			a.App = t.Foreground.Name
		}
	}
	return a
}

func Sort(agents []Agent) {
	slices.SortFunc(agents, func(a, b Agent) int {
		if difference := rank(a.Status) - rank(b.Status); difference != 0 {
			return difference
		}
		if a.Address < b.Address {
			return -1
		}
		if a.Address > b.Address {
			return 1
		}
		return 0
	})
}

func rank(status string) int {
	switch status {
	case "blocked":
		return 0
	case "error":
		return 1
	case "done":
		return 2
	case "working":
		return 3
	case "idle":
		return 5
	default:
		return 4
	}
}

func Label(status string) string {
	switch status {
	case "working":
		return "Working"
	case "blocked":
		return "Waiting"
	case "done":
		return "Finished"
	case "idle":
		return "Ready"
	case "error":
		return "Error"
	default:
		return "Unknown"
	}
}
