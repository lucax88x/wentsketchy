//go:build darwin && cgo

//nolint:testpackage // Exercise the wire format against a private loopback port, never a live bar.
package sketchybar

import (
	"context"
	"crypto/rand"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func loopback(t *testing.T) *machLoopback {
	t.Helper()
	port, err := newMachLoopback()
	require.NoError(t, err)
	t.Cleanup(port.close)
	return port
}

type served struct {
	request []byte
	err     error
}

func serve(port *machLoopback, response *string) <-chan served {
	done := make(chan served, 1)
	go func() {
		request, err := port.serve(2*time.Second, response)
		done <- served{request, err}
	}()
	return done
}

func reply(text string) *string { return &text }

func TestUnitMachTransportSendsCLIMessageAndReadsReply(t *testing.T) {
	port := loopback(t)
	transport := port.transport(slog.New(slog.DiscardHandler))

	done := serve(port, reply(`{"items":["date"]}`))
	out, err := transport.Query(t.Context(), []string{"--query", "bar"})
	require.NoError(t, err)
	require.JSONEq(t, `{"items":["date"]}`, out)
	request := <-done
	require.NoError(t, request.err)
	require.Equal(t, []byte("--query\x00bar\x00\x00"), request.request)

	// SketchyBar acknowledges a mutation with an empty text.
	done = serve(port, reply(""))
	out, err = transport.Apply(t.Context(), []string{"--set", "date", "label=12:00"})
	require.NoError(t, err)
	require.Empty(t, out)
	require.Equal(t, []byte("--set\x00date\x00label=12:00\x00\x00"), (<-done).request)
}

func TestUnitMachTransportReportsFailureReplies(t *testing.T) {
	port := loopback(t)
	transport := port.transport(slog.New(slog.DiscardHandler))

	done := serve(port, reply("[!] Set: Item not found 'nope'\n"))
	_, err := transport.Apply(t.Context(), []string{"--set", "nope", "label=x"})
	require.ErrorContains(t, err, "Item not found 'nope'")
	require.NoError(t, (<-done).err)
}

func TestUnitMachTransportUnansweredMessages(t *testing.T) {
	port := loopback(t)
	transport := port.transport(slog.New(slog.DiscardHandler))

	// A query needs its reply: the context deadline bounds the wait.
	done := serve(port, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := transport.Query(ctx, []string{"--query", "bar"})
	require.ErrorIs(t, err, ErrNoReply)
	require.Less(t, time.Since(started), time.Second)
	require.NoError(t, (<-done).err)

	// A delivered mutation whose acknowledgement is late counts as applied, like the CLI.
	done = serve(port, nil)
	_, err = transport.Apply(t.Context(), []string{"--set", "date", "label=x"})
	require.NoError(t, err)
	require.NoError(t, (<-done).err)

	// Cancellation is noticed while waiting and is never reported as success.
	done = serve(port, nil)
	ctx, cancel = context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	started = time.Now()
	_, err = transport.Apply(ctx, []string{"--set", "date", "label=x"})
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(started), 500*time.Millisecond)
	require.NoError(t, (<-done).err)
}

func TestUnitMachTransportMissingServiceFails(t *testing.T) {
	// A random bar name has no bootstrap service, so nothing is contacted.
	transport, err := NewMachTransport(slog.New(slog.DiscardHandler), "wentsketchy-unit-"+rand.Text())
	require.NoError(t, err)
	_, err = transport.Apply(t.Context(), []string{"--set", "date", "label=x"})
	require.ErrorContains(t, err, "look up git.felix.wentsketchy-unit-")
	_, err = transport.Query(t.Context(), []string{"--query", "bar"})
	require.ErrorContains(t, err, "look up")
}

const cgoEnabled = true
