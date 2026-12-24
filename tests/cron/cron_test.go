// Package cron_test covers when Scheduled Runs are due.
package cron_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"edgerunner/internal/biz"
)

// due returns the next times of a schedule after from, in its time zone.
func due(t *testing.T, expression, zone, from string, count int) []string {
	t.Helper()
	schedule, err := biz.ParseCron(expression, zone)
	if err != nil {
		t.Fatal(err)
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, from)
	if err != nil {
		t.Fatal(err)
	}
	var times []string
	for range count {
		next := schedule.Next(at)
		if !next.After(at) {
			t.Fatalf("Next(%s) = %s", at, next)
		}
		at = next
		times = append(times, at.In(location).Format("2006-01-02T15:04Z07:00"))
	}
	return times
}

func TestCronTimes(t *testing.T) {
	t.Parallel()
	// In New York, 2026-03-08 has no 02:00 to 02:59, and 2026-11-01 has 01:00 to
	// 01:59 twice. On Lord Howe Island the clock moves by half an hour, on
	// 2026-10-04 from 02:00 to 02:30.
	for _, tt := range []struct {
		name, expression, zone, from string
		want                         []string
	}{
		{"every weekday at a local time", "30 2 * * 1-5", "Asia/Jakarta", "2026-01-02T00:00:00Z", []string{"2026-01-05T02:30+07:00", "2026-01-06T02:30+07:00"}},
		{"names of days", "0 9 * * MON", "UTC", "2026-01-01T00:00:00Z", []string{"2026-01-05T09:00Z", "2026-01-12T09:00Z"}},
		{"summer and winter keep the local time", "0 6 7,8,9 3 *", "America/New_York", "2026-03-01T00:00:00Z",
			[]string{"2026-03-07T06:00-05:00", "2026-03-08T06:00-04:00", "2026-03-09T06:00-04:00"}},
		{"a skipped time runs once, when the clock has moved", "0,30 2 * * *", "America/New_York", "2026-03-08T05:00:00Z",
			[]string{"2026-03-08T03:00-04:00", "2026-03-09T02:00-04:00"}},
		{"a skipped time and the one it moves to are one", "0 2,3 * * *", "America/New_York", "2026-03-08T05:00:00Z",
			[]string{"2026-03-08T03:00-04:00", "2026-03-09T02:00-04:00"}},
		{"a repeated time runs the first time", "30 1 * * *", "America/New_York", "2026-11-01T04:00:00Z",
			[]string{"2026-11-01T01:30-04:00", "2026-11-02T01:30-05:00"}},
		{"asked during the repeated hour", "45 1 * * *", "America/New_York", "2026-11-01T06:10:00Z", []string{"2026-11-02T01:45-05:00"}},
		{"every hour goes by elapsed time", "0 * * * *", "America/New_York", "2026-11-01T04:30:00Z",
			[]string{"2026-11-01T01:00-04:00", "2026-11-01T01:00-05:00", "2026-11-01T02:00-05:00"}},
		{"every hour has no gap", "*/30 * * * *", "America/New_York", "2026-03-08T06:30:00Z",
			[]string{"2026-03-08T03:00-04:00", "2026-03-08T03:30-04:00"}},
		{"a change by half an hour", "10,40 2 * * *", "Australia/Lord_Howe", "2026-10-03T14:00:00Z",
			[]string{"2026-10-04T02:30+11:00", "2026-10-04T02:40+11:00", "2026-10-05T02:10+11:00"}},
		{"a leap day", "0 0 29 2 *", "UTC", "2026-01-01T00:00:00Z", []string{"2028-02-29T00:00Z"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := due(t, tt.expression, tt.zone, tt.from, len(tt.want)); !slices.Equal(got, tt.want) {
				t.Errorf("due = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInvalidCron(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ expression, zone, field string }{
		{"", "UTC", "cron"}, {"* * * *", "UTC", "cron"}, {"0 0 * * * *", "UTC", "cron"}, {"60 * * * *", "UTC", "cron"}, {"@daily", "UTC", "cron"},
		{"@every 1s", "UTC", "cron"}, {"TZ=UTC", "UTC", "cron"}, {"CRON_TZ=Asia/Tokyo 0 0 * * *", "UTC", "cron"},
		{"0 0 31 2 *", "UTC", "cron"}, // Never.
		{"0 0 * * *", "Mars/Olympus", "timeZone"}, {"0 0 * * *", "", "timeZone"}, {"0 0 * * *", "Local", "timeZone"}, {"0 0 * * *", "../UTC", "timeZone"},
	} {
		_, err := biz.ParseCron(tt.expression, tt.zone)
		if invalid, ok := errors.AsType[*biz.InvalidField](err); !ok || invalid.Field != tt.field || !errors.Is(err, biz.InvalidScheduledRun) {
			t.Errorf("ParseCron(%q, %q) = %v, want an InvalidField for %s", tt.expression, tt.zone, err, tt.field)
		}
	}
}
