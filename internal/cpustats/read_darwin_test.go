//go:build darwin && cgo

//nolint:testpackage // Inject counter reads so routine tests never sample the host CPU.
package cpustats

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUnitSampleCancellation(t *testing.T) {
	counters := func() (ticks, error) { return ticks{1, 2, 3, 4}, nil }
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := readSample(ctx, counters)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), time.Second)
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	_, err = readSample(ctx, counters)
	require.ErrorIs(t, err, context.Canceled)
}

func TestUnitEmptySampleIncludesMeasuredDuration(t *testing.T) {
	_, err := readSample(t.Context(), func() (ticks, error) { return ticks{1, 2, 3, 4}, nil })
	require.ErrorContains(t, err, "sample_duration=")
	require.ErrorContains(t, err, "before=[1 2 3 4] after=[1 2 3 4]")
}
