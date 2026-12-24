package support

import (
	"testing"
	"time"
)

// pollInterval is how often Await and Eventually look.
const pollInterval = 50 * time.Millisecond

// Await reads a value again and again until done accepts it, and returns that
// one. After limit, the test fails with what describe says about the last one.
func Await[T any](t *testing.T, limit time.Duration, read func() T, done func(T) bool, describe func(T) string) T {
	t.Helper()
	for deadline := time.Now().Add(limit); ; time.Sleep(pollInterval) {
		value := read()
		if done(value) {
			return value
		}
		if time.Now().After(deadline) {
			t.Fatal(describe(value))
		}
	}
}

// Eventually waits up to 20 seconds until done returns true.
func Eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	Await(t, 20*time.Second, done, func(ok bool) bool { return ok }, func(bool) string { return "timed out waiting until " + what })
}
