package biz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

const (
	// lostWorkInterval is how often work is looked for that a revocation missed.
	lostWorkInterval = 15 * time.Second
	// lostWorkGrace is how long StopJob leaves alone what has just started.
	lostWorkGrace = 5 * time.Second
	// afterRevokeTimeout bounds stopping what a removed member has going on while
	// the request that removed them waits.
	afterRevokeTimeout = 10 * time.Second
)

// ActiveWork is what is queued or running.
type ActiveWork struct {
	Turns []ChatTurn
	Runs  []TestRun
}

// OutsiderWorkRepo finds what acts for users in Projects that they neither own
// nor are members of. An empty projectID or userID stands for all. Work without
// a user, because the account was deleted, does not count.
type OutsiderWorkRepo interface {
	// SuspendOutsiderSchedules suspends the enabled Scheduled Runs with
	// SuspendedOwnerRemoved.
	SuspendOutsiderSchedules(ctx context.Context, projectID, userID string) error
	OutsiderWork(ctx context.Context, projectID, userID string) (ActiveWork, error)
}

// AccessChanges tells the live connections of a user, in every process, to check
// at once what the user may still do. They also check from time to time, so
// nothing depends on it.
type AccessChanges interface {
	Announce(ctx context.Context, userID string) error
	// Watch signals after each Announce, and now and then without one. The caller
	// calls stop.
	Watch(ctx context.Context, userID string) (changed <-chan struct{}, stop func())
}

// LostAccess ends what users have going on in Projects that they were removed
// from. It changes nothing for who owns the Project or is a member of it.
type LostAccess struct {
	Repo    OutsiderWorkRepo
	Changes AccessChanges
	Chats   ChatUsecase
	Runs    TestRunUsecase
	Logger  *slog.Logger
}

// StopWork ends all that the user has going on in the Project, in every process:
// the live connections that they may not have any more, queued and running turns
// and Test Runs, however these were launched, control of browsers and the
// Scheduled Runs that act for them. Everything stored stays.
//
// Call it once the user has lost their membership. An empty projectID or userID
// stands for all, but then live connections end only with their next check.
// Calling it again does no harm. StopJob stops the running turns and Test Runs
// that it missed because of an error, and queued ones do not start. It leaves
// schedules alone, because a revocation suspends them in its own transaction.
func (l LostAccess) StopWork(ctx context.Context, projectID, userID string) error {
	var announced error
	if userID != "" {
		announced = l.Changes.Announce(ctx, userID)
	}
	suspended := l.Repo.SuspendOutsiderSchedules(ctx, projectID, userID)
	work, err := l.Repo.OutsiderWork(ctx, projectID, userID)
	if err != nil {
		err = fmt.Errorf("list the work of removed members: %w", err)
	}
	return errors.Join(announced, suspended, err, l.stop(ctx, work))
}

// stop cancels the turns and Test Runs of work.
func (l LostAccess) stop(ctx context.Context, work ActiveWork) error {
	var errs []error
	// Turns first, so that no agent launches another run.
	for _, turn := range work.Turns {
		l.Logger.InfoContext(ctx, "stopping the chat turn of a removed member", "turn_id", turn.ID, "project_id", turn.ProjectID)
		if err := l.Chats.stopTurn(ctx, turn); err != nil {
			errs = append(errs, fmt.Errorf("stop chat turn %s: %w", turn.ID, err))
		}
	}
	for _, run := range work.Runs {
		l.Logger.InfoContext(ctx, "stopping the test run of a removed member", "test_run_id", run.ID, "project_id", run.ProjectID)
		if err := l.Runs.stopForLostAccess(ctx, run.ID); err != nil {
			errs = append(errs, fmt.Errorf("stop test run %s: %w", run.ID, err))
		}
	}
	return errors.Join(errs...)
}

// StopJob stops running turns and runs that nothing stopped when their users
// were removed, for example because the process died. Queued ones, and those that
// count as running but still check whether they may start, find out by themselves
// and then say why they did not.
func (l LostAccess) StopJob() PeriodicJob {
	return PeriodicJob{Name: "lost_access.stop", Every: lostWorkInterval, Run: func(ctx context.Context) error {
		work, err := l.Repo.OutsiderWork(ctx, "", "")
		if err != nil {
			return fmt.Errorf("list the work of removed members: %w", err)
		}
		starting := func(started *time.Time) bool { return started == nil || time.Since(*started) < lostWorkGrace }
		work.Turns = slices.DeleteFunc(work.Turns, func(t ChatTurn) bool { return starting(t.StartedAt) })
		work.Runs = slices.DeleteFunc(work.Runs, func(r TestRun) bool { return starting(r.StartedAt) })
		return l.stop(ctx, work)
	}}
}
