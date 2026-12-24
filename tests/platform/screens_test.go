package platform_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

// screensOf returns the screens as one process sees them, which reaches the
// Redis of the stack at addr.
func screensOf(t *testing.T, stack *support.Stack, addr string) *data.Screens {
	t.Helper()
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	cache := data.OpenRedis(addr, db)
	t.Cleanup(func() { cache.Close() })
	return &data.Screens{Redis: cache, TTL: leaseTTL, Window: 100 << 10}
}

// offer offers a screen until the test or the returned function ends it.
func offer(t *testing.T, screens *data.Screens, screen string, limit int, watch func(ctx context.Context, viewer io.ReadWriter)) (withdraw func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var offering sync.WaitGroup
	offering.Go(func() { screens.Offer(ctx, screen, limit, watch) })
	withdraw = func() {
		cancel()
		offering.Wait()
	}
	t.Cleanup(withdraw)
	return withdraw
}

// connect waits until the screen is on offer and has room.
func connect(t *testing.T, screens *data.Screens, screen string) io.ReadWriteCloser {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		conn, err := screens.Connect(t.Context(), screen)
		if err == nil {
			t.Cleanup(func() { conn.Close() })
			return conn
		}
		if !errors.Is(err, biz.ErrNoScreen) && !errors.Is(err, biz.ErrTooManyViewers) || time.Now().After(deadline) {
			t.Fatalf("Connect: %v", err)
		}
	}
}

func TestScreensCarryBytesBetweenProcesses(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	worker, api := screensOf(t, stack, stack.Env["REDIS_ADDR"]), screensOf(t, stack, stack.Env["REDIS_ADDR"])
	screen := uuid.NewString()
	if _, err := api.Connect(t.Context(), screen); !errors.Is(err, biz.ErrNoScreen) {
		t.Errorf("Connect before the offer = %v, want ErrNoScreen", err)
	}
	withdraw := offer(t, worker, screen, 3, func(_ context.Context, viewer io.ReadWriter) {
		_, _ = io.Copy(viewer, viewer) // An echo.
	})
	var viewers sync.WaitGroup
	for range 3 {
		conn := connect(t, api, screen)
		sent := make([]byte, 700<<10) // Several times what may wait.
		rand.Read(sent)
		viewers.Go(func() {
			defer conn.Close()
			go conn.Write(sent) //nolint:errcheck // Reading notices.
			got := make([]byte, len(sent))
			if _, err := io.ReadFull(conn, got); err != nil || !bytes.Equal(got, sent) {
				t.Errorf("the echo differs, %v", err)
			}
		})
	}
	viewers.Wait()
	last := connect(t, api, screen)
	if _, err := io.WriteString(last, "bye"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); queued(t, stack) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the echo does not reach Redis")
		}
	}
	withdraw()
	if got, err := io.ReadAll(last); err != nil || string(got) != "bye" {
		t.Errorf("after the end of the offer: %q, %v", got, err)
	}
	if _, err := api.Connect(t.Context(), screen); !errors.Is(err, biz.ErrNoScreen) {
		t.Errorf("Connect after the offer = %v, want ErrNoScreen", err)
	}
}

func TestSlowViewerHoldsUpNobody(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	worker, api := screensOf(t, stack, stack.Env["REDIS_ADDR"]), screensOf(t, stack, stack.Env["REDIS_ADDR"])
	screen := uuid.NewString()
	const total = 2 << 20
	ended := make(chan error, 2)
	offer(t, worker, screen, 2, func(_ context.Context, viewer io.ReadWriter) {
		_, err := viewer.Write(make([]byte, total))
		ended <- err
	})
	slow := connect(t, api, screen)
	quick := connect(t, api, screen)
	if _, err := api.Connect(t.Context(), screen); !errors.Is(err, biz.ErrTooManyViewers) {
		t.Errorf("Connect of a third viewer = %v, want ErrTooManyViewers", err)
	}
	if _, err := io.ReadFull(quick, make([]byte, total)); err != nil {
		t.Fatalf("the quick viewer: %v", err)
	}
	if err := <-ended; err != nil {
		t.Errorf("sending to the quick viewer: %v", err)
	}
	// The slow one waits for longer than a line lives that nobody attends.
	time.Sleep(leaseTTL + time.Second)
	if waiting := queued(t, stack); waiting < 50<<10 || waiting > 200<<10 {
		t.Errorf("%d bytes wait in Redis for the slow viewer, want about 100 KiB", waiting)
	}
	if _, err := io.ReadFull(slow, make([]byte, total)); err != nil {
		t.Errorf("the slow viewer: %v", err)
	}
}

// queued returns how much memory the bytes for viewers take in Redis.
func queued(t *testing.T, stack *support.Stack) (memory int64) {
	t.Helper()
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: stack.Env["REDIS_ADDR"], DB: db})
	defer client.Close()
	keys, err := client.Keys(t.Context(), "line:*:viewer").Result()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		n, err := client.MemoryUsage(t.Context(), key).Result()
		if err != nil && !errors.Is(err, redis.Nil) { // The viewer may have taken all just now.
			t.Fatal(err)
		}
		memory += n
	}
	return memory
}

func TestScreenConnectionEndsWithEitherSide(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	toWorker, toAPI := newRedisLink(t, stack.Env["REDIS_ADDR"]), newRedisLink(t, stack.Env["REDIS_ADDR"])
	worker, api := screensOf(t, stack, toWorker.addr), screensOf(t, stack, toAPI.addr)
	screen := uuid.NewString()
	left := make(chan error, 1)
	offer(t, worker, screen, 1, func(_ context.Context, viewer io.ReadWriter) {
		_, err := viewer.Read(make([]byte, 1))
		left <- err
	})
	soon := func(what string, ended <-chan error) error {
		t.Helper()
		select {
		case err := <-ended:
			return err
		case <-time.After(5 * leaseTTL):
			t.Fatalf("%s does not notice", what)
			return nil
		}
	}

	conn := connect(t, api, screen)
	conn.Close()
	if err := soon("the worker", left); !errors.Is(err, io.EOF) {
		t.Errorf("after the viewer hung up: %v, want EOF", err)
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Error("a closed connection can be read")
	}

	// A process that dies says nothing, like one behind a frozen link.
	connect(t, api, screen)
	toAPI.set(linkFrozen)
	if err := soon("the worker", left); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("after the viewer was lost: %v, want an error", err)
	}
	toAPI.set(linkCut)
	toAPI.set(linkUp)
	conn = connect(t, api, screen)
	lost := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		lost <- err
	}()
	toWorker.set(linkFrozen)
	if err := soon("the viewer", lost); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("after the worker was lost: %v, want an error", err)
	}
	toWorker.set(linkCut)
}
