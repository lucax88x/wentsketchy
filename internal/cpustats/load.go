// Package cpustats collects aggregate CPU usage without persistent process state.
package cpustats

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/lucax88x/wentsketchy/internal/logging"
)

// Load contains percentages across all CPUs, normalized to a total of 100.
type Load struct {
	User   float64
	System float64
	Idle   float64
}

// Valid reports whether the sample is safe to display or push to a graph.
func (l Load) Valid() bool {
	for _, value := range []float64{l.User, l.System, l.Idle} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
			return false
		}
	}
	return math.Abs(l.User+l.System+l.Idle-100) <= 0.05
}

// Mach counters are unsigned 32-bit ticks in user, system, idle, nice order.
type ticks [4]uint32

func loadBetween(before, after ticks) (Load, error) {
	var delta [4]uint64
	var total uint64
	for idx := range delta {
		// Unsigned subtraction also handles a single counter wraparound.
		delta[idx] = uint64(after[idx] - before[idx])
		total += delta[idx]
	}
	if total == 0 {
		return Load{}, fmt.Errorf("cpu: no elapsed ticks: before=%v after=%v counter_order=user,system,idle,nice", before, after)
	}
	return Load{
		User:   float64(delta[0]+delta[3]) / float64(total) * 100,
		System: float64(delta[1]) / float64(total) * 100,
		Idle:   float64(delta[2]) / float64(total) * 100,
	}, nil
}

func parseTop(out string) (Load, error) {
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "CPU usage:") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "CPU usage:"))
		if len(fields) != 6 || fields[1] != "user," || fields[3] != "sys," || fields[5] != "idle" {
			break
		}
		user, err1 := strconv.ParseFloat(strings.TrimSuffix(fields[0], "%"), 64)
		system, err2 := strconv.ParseFloat(strings.TrimSuffix(fields[2], "%"), 64)
		idle, err3 := strconv.ParseFloat(strings.TrimSuffix(fields[4], "%"), 64)
		load := Load{User: user, System: system, Idle: idle}
		if err1 == nil && err2 == nil && err3 == nil && load.Valid() {
			return load, nil
		}
		break
	}
	return Load{}, fmt.Errorf("cpu: invalid top sample: expected CPU usage with user/sys/idle percentages; output=%q", logging.Excerpt(out))
}
