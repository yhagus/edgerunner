package platform_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/server"
	"edgerunner/tests/support"
)

// received is an event as a browser's EventSource dispatches it.
type received struct{ ID, Type, Data string }

// viewer reads one event stream the way the HTML standard says.
type viewer struct {
	*http.Response
	lines *bufio.Scanner
	// comments counts the comment lines so far, retry is the last value sent.
	comments int
	retry    string
}

// next returns the next event, or false at the end of the stream.
func (v *viewer) next() (received, bool) {
	var e received
	var text []string
	for v.lines.Scan() {
		line := v.lines.Text()
		if line == "" {
			if text == nil {
				e = received{}
				continue // An event without data is not dispatched.
			}
			e.Data = strings.Join(text, "\n")
			return e, true
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "":
			v.comments++
		case "id":
			e.ID = value
		case "event":
			e.Type = value
		case "data":
			text = append(text, value)
		case "retry":
			v.retry = value
		}
	}
	return received{}, false
}

// take returns the next n events.
func (v *viewer) take(t *testing.T, n int) []received {
	t.Helper()
	var all []received
	for range n {
		e, ok := v.next()
		if !ok {
			t.Fatalf("stream ended after %d events (%v), want %d", len(all), v.lines.Err(), n)
		}
		all = append(all, e)
	}
	return all
}

// wantEnd requires that the stream ends without another event.
func (v *viewer) wantEnd(t *testing.T) {
	t.Helper()
	if e, ok := v.next(); ok || v.lines.Err() != nil {
		t.Errorf("stream goes on with %+v, %v, want a clean end", e, v.lines.Err())
	}
}

// liveStage serves the live events of Test Runs to a signed-in viewer.
type liveStage struct {
	rawServer
	stack  *support.Stack
	viewer support.Account
}

func openRedis(t *testing.T, stack *support.Stack, addr string) *data.Redis {
	t.Helper()
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	redis := data.OpenRedis(addr, db)
	t.Cleanup(func() { redis.Close() })
	return redis
}

func startLive(t *testing.T, stack *support.Stack, events biz.LiveEvents) liveStage {
	t.Helper()
	route := server.RawRoute{Operation: "test_runs.events", Path: "/api/v1/test-runs/{id}/events", Permission: "test_runs:read", Live: true,
		Serve: func(w http.ResponseWriter, r *http.Request) error {
			return server.ServeLiveEvents(w, r, events, "test-run:"+mux.Vars(r)["id"])
		}}
	return liveStage{startRaw(t, stack, 1000, route), stack, stack.Start(t).SignIn(t, biz.RoleViewer)}
}

// watch opens the stream of run through a signed URL, as EventSource does.
func (s liveStage) watch(t *testing.T, run, lastEventID string) *viewer {
	t.Helper()
	path := "/api/v1/test-runs/" + run + "/events"
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute) // Longer than any test waits for an event.
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", s.URL+s.signed(t, s.stack, s.viewer, path, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	return &viewer{Response: res, lines: lines}
}

type step struct {
	N int `json:"n"`
}

func publishSteps(t *testing.T, events biz.LiveEvents, subject string, from, to int) {
	t.Helper()
	for n := from; n <= to; n++ {
		if err := events.Publish(t.Context(), subject, "step", step{n}); err != nil {
			t.Fatalf("Publish step %d: %v", n, err)
		}
	}
}

// wantSteps requires the steps from..to in order.
func wantSteps(t *testing.T, got []received, from int) {
	t.Helper()
	for i, e := range got {
		if want := fmt.Sprintf(`{"n":%d}`, from+i); e.Type != "step" || e.Data != want || e.ID == "" {
			t.Fatalf("event %d = %+v, want step %s with an ID", i, e, want)
		}
	}
}

func TestViewersFollowASubject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	run := uuid.NewString()
	// The publisher is another process than the one serving viewers.
	publisher := &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	stage := startLive(t, stack, &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])})

	early := stage.watch(t, run, "")
	if early.StatusCode != 200 || early.Header.Get("Content-Type") != "text/event-stream" ||
		early.Header.Get("X-Accel-Buffering") != "no" || early.Header.Get("Cache-Control") != "no-store, no-transform" {
		t.Fatalf("stream = %d %v, want an unbuffered event stream", early.StatusCode, early.Header)
	}
	const steps = 1200 // More than one read returns.
	publishSteps(t, publisher, "test-run:"+run, 1, 600)
	done := make(chan struct{})
	go func() {
		defer close(done)
		publishSteps(t, publisher, "test-run:"+run, 601, steps)
	}()
	defer func() { <-done }()
	midway := stage.watch(t, run, "") // Replay and live events meet here.
	seen := early.take(t, steps)
	wantSteps(t, seen, 1)
	wantSteps(t, midway.take(t, steps), 1)
	early.Body.Close()
	<-done
	// Looking for events only when idle, every 15 seconds, would be too late.
	published := time.Now()
	publishSteps(t, publisher, "test-run:"+run, steps+1, steps+1)
	wantSteps(t, midway.take(t, 1), steps+1)
	if took := time.Since(published); took > 5*time.Second {
		t.Errorf("a live event took %v", took)
	}

	const text = "a\nb\r\nc\rd \u2028 : <data>\n\ndata: x\n\nid: 7\n\n"
	if err := publisher.Publish(t.Context(), "test-run:"+run, "log", map[string]string{"text": text}); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Finish(t.Context(), "test-run:"+run, "finished", step{0}); err != nil {
		t.Fatal(err)
	}
	resumed := stage.watch(t, run, seen[steps-2].ID)
	wantSteps(t, resumed.take(t, 2), steps)
	var final received
	for name, v := range map[string]*viewer{"connected": midway, "resumed": resumed} {
		last := v.take(t, 2)
		var log struct{ Text string }
		if err := json.Unmarshal([]byte(last[0].Data), &log); err != nil || last[0].Type != "log" || log.Text != text {
			t.Errorf("%s viewer: log = %+v, %v, want %q", name, last[0], err, text)
		}
		if final = last[1]; final.Type != "finished" {
			t.Errorf("%s viewer: last event = %+v, want finished", name, final)
		}
		v.wantEnd(t)
	}
	// 204 is how EventSource learns to stop reconnecting.
	again := stage.watch(t, run, final.ID)
	if body, _ := io.ReadAll(again.Body); again.StatusCode != http.StatusNoContent || len(body) > 0 {
		t.Errorf("reconnect after the final event = %d %q, want 204", again.StatusCode, body)
	}
}

// eventuallyGone is ample for every bounded wait on Redis.
const eventuallyGone = 8 * time.Second

func TestViewerLearnsThatEventsAreMissing(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	redis := openRedis(t, stack, stack.Env["REDIS_ADDR"])
	events := &data.LiveEvents{Redis: redis, Limits: data.LiveEventLimits{Events: 5}}
	stage := startLive(t, stack, events)
	run := uuid.NewString()
	publishSteps(t, events, "test-run:"+run, 1, 5)
	kept := stage.watch(t, run, "").take(t, 5)
	wantSteps(t, kept, 1)
	publishSteps(t, events, "test-run:"+run, 6, 8)

	reset := received{Type: "reset", Data: "{}"}
	other := uuid.NewString()
	publishSteps(t, events, "test-run:"+other, 1, 1)
	foreign := stage.watch(t, other, "").take(t, 1)[0].ID
	for name, id := range map[string]string{
		"first connect": "", "too old": kept[1].ID, "of another stream": foreign, "in the future": kept[4].ID + "0",
		"negative": strings.Split(kept[0].ID, "-")[0] + "--1", "not an ID": "x y",
	} {
		got := stage.watch(t, run, id).take(t, 6)
		if got[0] != reset {
			t.Errorf("%s: first event = %+v, want %+v", name, got[0], reset)
		}
		wantSteps(t, got[1:], 4)
	}
	// The oldest kept event follows the last one seen: nothing is missing.
	wantSteps(t, stage.watch(t, run, kept[2].ID).take(t, 5), 4)

	// EventSource cannot set the header on a first connect.
	path := "/api/v1/test-runs/" + run + "/events"
	res := stage.get(t, path+"?lastEventId="+kept[3].ID, stage.viewer.AccessToken)
	wantSteps(t, (&viewer{Response: res, lines: bufio.NewScanner(res.Body)}).take(t, 4), 5)
}

func TestLiveEventsExpire(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	events := &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"]), Idle: 200 * time.Millisecond,
		Limits: data.LiveEventLimits{Retention: time.Second, FinishedRetention: time.Second}}
	stage := startLive(t, stack, events)
	run := uuid.NewString()
	publishSteps(t, events, "test-run:"+run, 1, 3)
	if err := events.Finish(t.Context(), "test-run:"+run, "finished", step{0}); err != nil {
		t.Fatal(err)
	}
	if err := events.Publish(t.Context(), "test-run:"+run, "step", step{4}); !errors.Is(err, biz.ErrSubjectFinished) {
		t.Errorf("Publish after the final event = %v, want ErrSubjectFinished", err)
	}
	last := stage.watch(t, run, "").take(t, 4)[3]
	time.Sleep(1200 * time.Millisecond) // Redis has its own clock.
	late := stage.watch(t, run, last.ID)
	if got := late.take(t, 1)[0]; got.Type != "reset" {
		t.Errorf("after the events expired = %+v, want reset", got)
	}
	// A subject that starts again is told apart from its earlier events.
	publishSteps(t, events, "test-run:"+run, 1, 2)
	wantSteps(t, late.take(t, 2), 1)
	if got := stage.watch(t, run, last.ID).take(t, 1)[0]; got.Type != "reset" {
		t.Errorf("ID from before the restart = %+v, want reset", got)
	}
}

func TestSlowViewerDoesNotHoldUpOthers(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	events := &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	stage := startLive(t, stack, events)
	run := uuid.NewString()
	slow := stage.watch(t, run, "")
	type chunk struct {
		N    int    `json:"n"`
		Text string `json:"text"`
	}
	const chunks = 400
	text := strings.Repeat("x", 64<<10) // 25 MiB in all, more than the connection and Redis hold.
	started := time.Now()
	for n := 1; n <= chunks; n++ {
		if err := events.Publish(t.Context(), "test-run:"+run, "chunk", chunk{n, text}); err != nil {
			t.Fatalf("Publish chunk %d after %v: %v", n, time.Since(started), err)
		}
	}
	if err := events.Finish(t.Context(), "test-run:"+run, "finished", nil); err != nil {
		t.Fatal(err)
	}
	last, resets := 0, 0
	for {
		e, ok := slow.next()
		if !ok || e.Type == "finished" {
			break
		}
		if e.Type == "reset" {
			resets, last = resets+1, 0
			continue
		}
		var got chunk
		if err := json.Unmarshal([]byte(e.Data), &got); err != nil {
			t.Fatal(err)
		}
		if last != 0 && got.N != last+1 {
			t.Fatalf("chunk %d follows %d without a reset", got.N, last)
		}
		last = got.N
	}
	if last != chunks || resets == 0 {
		t.Errorf("slow viewer ended at chunk %d after %d resets, want %d after at least one", last, resets, chunks)
	}
}

func TestQuietStreamStaysAlive(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	events := &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"]), Idle: 100 * time.Millisecond}
	stage := startLive(t, stack, events)
	run := uuid.NewString()
	v := stage.watch(t, run, "")
	time.Sleep(time.Second)
	publishSteps(t, events, "test-run:"+run, 1, 1)
	wantSteps(t, v.take(t, 1), 1)
	if v.comments < 3 || v.comments > 11 || v.retry != "2000" {
		t.Errorf("quiet second = %d comments, retry %q, want about 10 and 2000", v.comments, v.retry)
	}
	req, err := http.NewRequestWithContext(t.Context(), "HEAD", stage.URL+"/api/v1/test-runs/"+run+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+stage.viewer.AccessToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Errorf("HEAD = %d %v, want the headers of a stream", res.StatusCode, res.Header)
	}
}

func TestLiveEventsWhileRedisIsAway(t *testing.T) {
	t.Parallel()
	for _, fault := range []linkState{linkCut, linkFrozen} {
		t.Run(string(fault), func(t *testing.T) {
			t.Parallel()
			stack := support.NewStack(t, nil)
			link := newRedisLink(t, stack.Env["REDIS_ADDR"])
			events := &data.LiveEvents{Redis: openRedis(t, stack, link.addr), Idle: time.Second}
			stage := startLive(t, stack, events)
			run := uuid.NewString()
			publishSteps(t, events, "test-run:"+run, 1, 2)
			v := stage.watch(t, run, "")
			seen := v.take(t, 2)

			link.set(fault)
			started := time.Now()
			if e, ok := v.next(); ok {
				t.Errorf("open stream goes on with %+v, want its end", e)
			}
			stage.wantError(t, "/api/v1/test-runs/"+run+"/events", stage.viewer.AccessToken, 503, "SERVICE_UNAVAILABLE")
			if err := events.Publish(t.Context(), "test-run:"+run, "step", step{3}); !errors.Is(err, biz.Unavailable) {
				t.Errorf("Publish = %v, want Unavailable", err)
			}
			if took := time.Since(started); took > 2*eventuallyGone {
				t.Errorf("failures took %v", took)
			}

			link.set(linkUp)
			// A connection from before the outage may cost one more attempt.
			deadline := time.Now().Add(eventuallyGone)
			for events.Publish(t.Context(), "test-run:"+run, "step", step{4}) != nil {
				if time.Now().After(deadline) {
					t.Fatal("Publish still fails after Redis came back")
				}
			}
			got := stage.watch(t, run, seen[1].ID).take(t, 2)
			if got[0].Type != "reset" {
				t.Errorf("after a lost event = %+v, want reset", got[0])
			}
			wantSteps(t, got[1:], 4)
		})
	}
}

func TestPublishRejectsUnusableEvents(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	events := &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	for _, eventType := range []string{"", "a\nb", "Step", "open", "error", "reset"} {
		if err := events.Publish(t.Context(), "test-run:x", eventType, nil); err == nil {
			t.Errorf("Publish of type %q = nil, want an error", eventType)
		}
	}
	if err := events.Publish(t.Context(), "test-run:x", "step", strings.Repeat("x", 512<<10)); !errors.Is(err, biz.ErrEventTooLarge) {
		t.Errorf("Publish of 512 KiB = %v, want ErrEventTooLarge", err)
	}
}
