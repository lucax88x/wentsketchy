package items

import (
	"context"
	"log/slog"
	"time"

	"github.com/lucax88x/wentsketchy/internal/sketchybar"
)

type CalendarJob struct {
	logger     *slog.Logger
	sketchybar sketchybar.API
}

func NewCalendarJob(
	logger *slog.Logger,
	sketchybar sketchybar.API,
) *CalendarJob {
	return &CalendarJob{
		logger:     logger,
		sketchybar: sketchybar,
	}
}

func (j *CalendarJob) Start(ctx context.Context) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				j.logger.ErrorContext(ctx, "calendar job: recovered from panic", slog.Any("panic", r))
				// Restart the job after a panic
				time.Sleep(time.Second * 5)
				j.logger.DebugContext(ctx, "calendar job: restarting after panic")
				j.Start(ctx)
			}
		}()

		j.logger.DebugContext(ctx, "calendar job: starting")

		for {
			// Calculate time until the next minute
			now := time.Now()
			nextMinute := now.Truncate(time.Minute).Add(time.Minute)
			sleepDuration := time.Until(nextMinute)

			j.logger.DebugContext(ctx, "calendar job: sleeping until next minute", 
				slog.Duration("duration", sleepDuration))

			select {
			case <-time.After(sleepDuration):
				// Trigger calendar update
				j.logger.DebugContext(ctx, "calendar job: triggering update")
				if err := j.sketchybar.Run(ctx, []string{"--update", "calendar"}); err != nil {
					j.logger.ErrorContext(ctx, "calendar job: could not trigger calendar_update", slog.Any("error", err))
				}
			case <-ctx.Done():
				j.logger.DebugContext(ctx, "calendar job: stopping due to context cancellation")
				return
			}
		}
	}()
}
