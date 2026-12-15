package sketchybar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/lucax88x/wentsketchy/internal/command"
)

// TransportVariable selects how commands reach SketchyBar: "mach" (default) or "cli".
const TransportVariable = "WENTSKETCHY_SKETCHYBAR_TRANSPORT"

const (
	TransportMach = "mach"
	TransportCLI  = "cli"
)

// nativeTestBarVariable marks a native test fixture, whose wrapper script
// validates routing before any command reaches the isolated bar.
const nativeTestBarVariable = "WENTSKETCHY_TEST_BAR"

// applyReplyWait bounds how long a mutation waits for SketchyBar's
// acknowledgement. The CLI gives up after 100 ms and reports success.
const applyReplyWait = time.Second

// queryReplyWait bounds a query when its context carries no earlier deadline.
const queryReplyWait = 5 * time.Second

// ErrNoReply means SketchyBar received the message but did not answer in time.
var ErrNoReply = errors.New("sketchybar: no reply")

// Transport delivers one SketchyBar message, encoded as CLI arguments.
type Transport interface {
	// Apply sends a mutation. A delivered message whose acknowledgement is
	// late still counts as applied, as it does for the CLI.
	Apply(ctx context.Context, arg []string) (string, error)
	// Query sends a message whose reply the caller needs.
	Query(ctx context.Context, arg []string) (string, error)
}

// NewTransport picks the transport named by TransportVariable. Native test
// fixtures always use the CLI, so their routing wrapper stays in the path.
func NewTransport(logger *slog.Logger, runner command.Runner, getenv func(string) string) (Transport, error) {
	cli := NewCLITransport(runner)
	switch name := getenv(TransportVariable); name {
	case TransportCLI:
		return cli, nil
	case "", TransportMach:
		if getenv(nativeTestBarVariable) != "" {
			return cli, nil
		}
		mach, err := NewMachTransport(logger, BarName(getenv))
		if err != nil {
			logger.Debug("mach transport unavailable; using the sketchybar CLI", "error", err)
			return cli, nil
		}
		return mach, nil
	default:
		return nil, fmt.Errorf("sketchybar: unknown %s %q (want %q or %q)", TransportVariable, name, TransportMach, TransportCLI)
	}
}

// BarName is the instance SketchyBar exports to its scripts, as the CLI resolves it.
func BarName(getenv func(string) string) string {
	if name := getenv("BAR_NAME"); name != "" {
		return name
	}
	return "sketchybar"
}

// ServiceName is the Mach bootstrap service a SketchyBar instance listens on.
func ServiceName(barName string) string {
	return "git.felix." + barName
}

type cliTransport struct {
	runner command.Runner
}

// NewCLITransport runs the sketchybar executable found on PATH.
func NewCLITransport(runner command.Runner) Transport {
	return cliTransport{runner}
}

func (transport cliTransport) Apply(ctx context.Context, arg []string) (string, error) {
	return transport.run(ctx, arg)
}

func (transport cliTransport) Query(ctx context.Context, arg []string) (string, error) {
	return transport.run(ctx, arg)
}

func (transport cliTransport) run(ctx context.Context, arg []string) (string, error) {
	out, err := transport.runner.Run(ctx, "sketchybar", arg...)
	if err != nil {
		return "", fmt.Errorf("sketchybar: error while running. %w", err)
	}
	return out, nil
}

// EncodeMessage lays arguments out as the CLI does: each token NUL-terminated,
// and the message closed by an empty token.
func EncodeMessage(arg []string) ([]byte, error) {
	size := 1
	for _, token := range arg {
		if strings.IndexByte(token, 0) >= 0 {
			return nil, fmt.Errorf("sketchybar: argument contains a NUL byte: %q", token)
		}
		size += len(token) + 1
	}
	message := make([]byte, 0, size)
	for _, token := range arg {
		message = append(message, token...)
		message = append(message, 0)
	}
	return append(message, 0), nil
}

// ReplyError reports a failure reply, which the CLI prints to stderr before exiting 1.
func ReplyError(reply string) error {
	if len(reply) > 2 && reply[1] == '!' {
		return fmt.Errorf("sketchybar: %s", strings.TrimSpace(reply))
	}
	return nil
}
