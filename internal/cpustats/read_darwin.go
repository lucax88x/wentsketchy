//go:build darwin && cgo

package cpustats

/*
#include <mach/mach.h>
#include <mach/host_info.h>

static kern_return_t cpu_ticks(natural_t *ticks) {
    host_cpu_load_info_data_t info;
    mach_msg_type_number_t count = HOST_CPU_LOAD_INFO_COUNT;
    mach_port_t host = mach_host_self();
    kern_return_t result = host_statistics(host, HOST_CPU_LOAD_INFO,
                                          (host_info_t)&info, &count);
    mach_port_deallocate(mach_task_self(), host);
    if (result == KERN_SUCCESS) {
        for (int i = 0; i < CPU_STATE_MAX; i++) ticks[i] = info.cpu_ticks[i];
    }
    return result;
}
*/
import "C"

import (
	"context"
	"fmt"
	"time"

	"github.com/lucax88x/wentsketchy/internal/command"
)

// Read samples native CPU counters over a short, cancellable window.
func Read(ctx context.Context, _ command.Runner) (Load, error) {
	return readSample(ctx, readTicks)
}

func readSample(ctx context.Context, counters func() (ticks, error)) (Load, error) {
	if err := ctx.Err(); err != nil {
		return Load{}, err
	}
	started := time.Now()
	before, err := counters()
	if err != nil {
		return Load{}, err
	}
	timer := time.NewTimer(200 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return Load{}, ctx.Err()
	case <-timer.C:
	}
	if err := ctx.Err(); err != nil {
		return Load{}, err
	}
	after, err := counters()
	if err != nil {
		return Load{}, err
	}
	load, err := loadBetween(before, after)
	if err != nil {
		return Load{}, fmt.Errorf("cpu: sample_duration=%s: %w", time.Since(started), err)
	}
	return load, nil
}

func readTicks() (ticks, error) {
	var raw [4]C.natural_t
	if result := C.cpu_ticks(&raw[0]); result != C.KERN_SUCCESS {
		return ticks{}, fmt.Errorf("cpu: host_statistics failed: %d", int(result))
	}
	return ticks{uint32(raw[0]), uint32(raw[1]), uint32(raw[2]), uint32(raw[3])}, nil
}
