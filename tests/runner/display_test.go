package runner

import (
	"context"
	"image/color"
	"slices"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

var (
	red  = color.RGBA{255, 0, 0, 255}
	blue = color.RGBA{0, 0, 255, 255}
)

func TestViewersSeeTheScreenOfALiveRun(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.script(t, fake.Script{Playwright: []fake.Step{
		{WaitFor: "launched"}, {Screen: &fake.Screen{Color: "#ff0000"}}, {WaitFor: "seen"},
		{Screen: &fake.Screen{Color: "#0000ff", X: 10, Y: 20, Width: 5, Height: 5}}, {WaitFor: "over"},
	}})
	r := l.create(t, newWorkspace(t))
	ended := make(chan error, 1)
	go func() {
		_, err := r.Playwright(t.Context(), biz.PlaywrightRun{Mode: biz.PlaywrightLive, Timeout: time.Minute}, func(biz.PlaywrightEvent) {})
		ended <- err
	}()

	// Display waits for the browser to appear.
	time.AfterFunc(100*time.Millisecond, func() { _ = fake.Signal(l.dir, "launched") })
	var screens []*support.Screen
	for range 2 {
		conn, err := r.Display(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		screens = append(screens, support.WatchScreen(t, conn))
	}
	for _, s := range screens {
		s.Await(t, "red", support.Shows(12, 22, red))
	}
	if err := fake.Signal(l.dir, "seen"); err != nil {
		t.Fatal(err)
	}
	for _, s := range screens {
		if picture := s.Await(t, "blue", support.Shows(12, 22, blue)); picture.RGBAAt(9, 22) != red {
			t.Error("blue is not only where it was painted")
		}
	}

	// Nothing filters here: that is up to the control plane.
	for _, message := range [][]byte{{4, 1, 0, 0, 0, 0, 0, 'a'}, {5, 1, 0, 30, 0, 40}} {
		if err := screens[0].Send(message); err != nil {
			t.Fatal(err)
		}
	}
	want := []fake.Input{{RunnerID: r.ID(), Key: 'a', Down: true}, {RunnerID: r.ID(), Buttons: 1, X: 30, Y: 40}}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		input, err := fake.ReadInput(l.dir)
		if err == nil && slices.Equal(input, want) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("input = %+v, %v, want %+v", input, err, want)
		}
	}

	if err := fake.Signal(l.dir, "over"); err != nil {
		t.Fatal(err)
	}
	for _, s := range screens {
		if err := s.AwaitEnd(t); err != nil {
			t.Errorf("the screen ended with %v", err)
		}
	}
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

func TestDisplayEndsWithItsContextAndItsRunner(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.script(t, fake.Script{Playwright: []fake.Step{{Hang: fake.HangForever}}})
	r := l.create(t, newWorkspace(t))
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := r.Display(short); err == nil {
		t.Error("Display found a screen without a run")
	}
	go r.Playwright(t.Context(), biz.PlaywrightRun{Mode: biz.PlaywrightLive, Timeout: time.Minute}, func(biz.PlaywrightEvent) {}) //nolint:errcheck // The runner is destroyed.
	conn, err := r.Display(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s := support.WatchScreen(t, conn)
	if err := r.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	_ = s.AwaitEnd(t) // How it ends depends on what notices first.
	if _, err := r.Display(t.Context()); err == nil {
		t.Error("Display works on a destroyed runner")
	}
}
