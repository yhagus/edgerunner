package platform_test

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/server"
	"edgerunner/tests/support"
)

func TestWorkerDeletesExpiredArtifacts(t *testing.T) {
	t.Parallel()
	eachDriver(t, func(t *testing.T, stack *support.Stack) {
		blobs := &watchedBlobs{BlobStore: stack.Blobs(t)}
		store := stack.Artifacts(t)
		store.Blobs = blobs
		current := put(t, store, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "run.log"}, "current")
		short := *store
		short.Retention = -time.Second
		put(t, &short, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "run.log"}, "expired")
		kept := put(t, &short, biz.NewArtifact{Kind: biz.ArtifactThreadTranscript, Name: "session.jsonl", Keep: true}, "{}")

		stack.Start(t, "worker")
		eventually(t, "the expired artifact is gone", func() bool { return artifactRows(t, stack) == 2 })
		if _, err := stack.Blobs(t).Open(t.Context(), blobs.keys[1]); !errors.Is(err, biz.ErrBlobMissing) {
			t.Errorf("expired blob = %v, want ErrBlobMissing", err)
		}
		for _, a := range []biz.Artifact{current, kept} {
			if _, content, err := store.Open(t.Context(), a.ID, a.Name); err != nil {
				t.Errorf("Open(%s) = %v, want it to survive retention", a.Kind, err)
			} else {
				content.Close()
			}
		}
	})
}

// forgetfulRepo fails to delete metadata on demand.
type forgetfulRepo struct {
	biz.ArtifactRepo
	failDelete error
}

func (r *forgetfulRepo) DeleteArtifact(ctx context.Context, id string) error {
	if r.failDelete != nil {
		return r.failDelete
	}
	return r.ArtifactRepo.DeleteArtifact(ctx, id)
}

func TestRetentionRetriesHalfDeletedArtifacts(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	store := stack.Artifacts(t)
	blobs, repo := &watchedBlobs{BlobStore: store.Blobs}, &forgetfulRepo{ArtifactRepo: store.Repo}
	store.Blobs, store.Repo, store.Retention = blobs, repo, -time.Second
	put(t, store, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "a.log"}, "a")
	put(t, store, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "b.log"}, "b")

	outage := errors.New("storage outage")
	blobs.failDelete = outage
	if n, err := store.DeleteExpired(t.Context()); n != 0 || !errors.Is(err, outage) {
		t.Errorf("DeleteExpired without storage = %d, %v, want 0 and the outage", n, err)
	}
	if n := artifactRows(t, stack); n != 2 {
		t.Errorf("%d records after the storage outage, want both", n)
	}
	blobs.failDelete, repo.failDelete = nil, errors.New("database outage")
	if n, err := store.DeleteExpired(t.Context()); n != 0 || !errors.Is(err, repo.failDelete) {
		t.Errorf("DeleteExpired without a database = %d, %v, want 0 and the outage", n, err)
	}
	if n := artifactRows(t, stack); n != 2 {
		t.Errorf("%d records after the database outage, want both", n)
	}
	repo.failDelete = nil
	if n, err := store.DeleteExpired(t.Context()); n != 2 || err != nil {
		t.Errorf("DeleteExpired = %d, %v, want 2", n, err)
	}
	if n := artifactRows(t, stack); n != 0 {
		t.Errorf("%d records left, want none", n)
	}
}

// TestPeriodicJobRunsOncePerInterval runs three worker processes' worth of
// schedulers and queue servers against one Redis database.
func TestPeriodicJobRunsOncePerInterval(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	const every = 2 * time.Second
	var mu sync.Mutex
	runs := map[time.Time]int{}
	job := biz.PeriodicJob{Name: "count", Every: every, Run: func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("job runs without a deadline")
		}
		mu.Lock()
		defer mu.Unlock()
		runs[deadline.UTC()]++
		return errors.New("a failure must not stop the next run")
	}}
	logger := slog.New(slog.DiscardHandler)
	for range 3 {
		queue := data.NewQueue(stack.Env["REDIS_ADDR"], db)
		t.Cleanup(func() { queue.Close() })
		jobs := []biz.PeriodicJob{job}
		processor := data.NewQueueServer(stack.Env["REDIS_ADDR"], db, 2, logger, nil, jobs, nil)
		worker := server.NewWorker(processor, &data.PeriodicScheduler{Queue: queue, Jobs: jobs, Logger: logger})
		stopped := make(chan error, 1)
		go func() { stopped <- worker.Start(context.Background()) }()
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := errors.Join(worker.Stop(ctx), <-stopped); err != nil {
				t.Errorf("stop worker: %v", err)
			}
		})
	}
	eventually(t, "the job ran in three intervals", func() bool { mu.Lock(); defer mu.Unlock(); return len(runs) >= 3 })
	mu.Lock()
	defer mu.Unlock()
	for slot, n := range runs {
		if n != 1 || slot.Truncate(every) != slot {
			t.Errorf("job ran %d times in the interval ending %v, want once with the deadline at its end", n, slot)
		}
	}
}

// eventually waits up to 20 seconds for done.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
	}
}
