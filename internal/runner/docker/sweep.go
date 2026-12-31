package docker

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"edgerunner/internal/biz"
)

const (
	// SweepInterval is how often SweepJob runs.
	SweepInterval = 5 * time.Minute
	// stoppedGrace is how old a container must be to count as left behind when
	// it does not run. Younger ones are about to start, or just ended.
	stoppedGrace = 5 * time.Minute
)

// Sweep removes the runner containers that crashed processes left behind. It
// is safe while others use the same engine: it leaves containers alone that
// have no label of ours, and running ones until the time in their label.
//
// A running container hardly ever gets there, because its daemon ends with
// the connection to the process that started it.
func (l *Launcher) Sweep(ctx context.Context) error {
	list, err := l.engine.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", labelRunner)})
	if err != nil {
		return explain("list the runner containers", err)
	}
	var errs []error
	for _, c := range list.Items {
		// Separate deployments and contract suites can share the same engine.
		if c.HostConfig.NetworkMode != l.options.Network || !abandoned(c, time.Now()) {
			continue
		}
		l.options.Logger.Warn("removing a runner container that was left behind", "runner", c.Labels[labelRunner], "state", c.State)
		errs = append(errs, l.discard(ctx, c.ID))
	}
	return errors.Join(errs...)
}

func abandoned(c container.Summary, now time.Time) bool {
	switch c.State {
	case container.StateCreated, container.StateExited, container.StateDead:
		return now.Sub(time.Unix(c.Created, 0)) > stoppedGrace
	}
	expires, err := strconv.ParseInt(c.Labels[labelExpires], 10, 64)
	return err == nil && now.Unix() > expires
}

// SweepJob returns the periodic job that runs Sweep.
func (l *Launcher) SweepJob() biz.PeriodicJob {
	return biz.PeriodicJob{Name: "runners.sweep", Every: SweepInterval, Run: l.Sweep}
}
