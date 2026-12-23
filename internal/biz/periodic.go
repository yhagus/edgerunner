package biz

import (
	"context"
	"time"
)

// PeriodicJob is background work that repeats. Every worker process runs the
// same jobs, but only one of them runs a job in each interval: the wall clock
// divided into spans of Every. Work left over by an interval without a
// worker runs when one starts.
type PeriodicJob struct {
	// Name identifies the job in the queue, logs and metrics. Keep it stable.
	Name string
	// Every is the interval, at least a second.
	Every time.Duration
	// Run does the work. Its context ends with the interval, so runs never
	// overlap as long as Run returns then. A failed run is logged and not
	// repeated: the next interval's run must pick up what it left.
	Run func(ctx context.Context) error
}
