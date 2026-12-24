package biz

import (
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// cronFields accepts the five usual fields and no shortcuts such as @every.
var cronFields = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// CronSchedule says when a Scheduled Run is due. It follows the clocks of its
// time zone when they change:
//
//   - Times that the clock skips are due once, at the moment it moves.
//   - Times that it repeats are due the first time only.
//   - With * for the hour, the schedule goes by elapsed time, so every hour
//     counts, also a repeated one.
type CronSchedule struct {
	fields   cron.Schedule
	location *time.Location
	// everyHour is set when the hour is *.
	everyHour bool
}

// ParseCron reads a cron expression with the fields minute, hour, day of the
// month, month and day of the week, and the IANA name of a time zone. It
// returns an *InvalidField, also for a schedule that is never due.
func ParseCron(expression, timeZone string) (CronSchedule, error) {
	invalid := func(field, reason string) (CronSchedule, error) {
		return CronSchedule{}, &InvalidField{Code: InvalidScheduledRun, Field: field, Reason: reason}
	}
	const cronRules = "Expected five fields: minute, hour, day of the month, month and day of the week, such as 0 2 * * 1-5"
	parts := strings.Fields(expression)
	// The parser would take a time zone in front of the fields.
	if len(parts) != 5 || strings.Contains(expression, "=") {
		return invalid("cron", cronRules)
	}
	fields, err := cronFields.Parse(expression)
	if err != nil {
		return invalid("cron", cronRules)
	}
	location, err := time.LoadLocation(timeZone)
	// "" and "Local" would mean UTC and the zone of the server.
	if err != nil || timeZone == "" || location == time.Local {
		return invalid("timeZone", "Must be an IANA time zone, such as Asia/Jakarta or UTC")
	}
	s := CronSchedule{fields: fields, location: location, everyHour: parts[1] == "*"}
	if s.Next(time.Now()).IsZero() {
		return invalid("cron", "This date never comes")
	}
	return s, nil
}

// Next returns the first due time after t, or the zero time when there is none
// within five years.
func (s CronSchedule) Next(t time.Time) time.Time {
	if s.everyHour {
		return s.utc(s.fields.Next(t.In(s.location)))
	}
	// The fields are matched on a clock without changes. It shows the local
	// time, but calls it UTC.
	local := t.In(s.location)
	clock := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, time.UTC)
	for {
		clock = s.fields.Next(clock)
		if clock.IsZero() {
			return clock
		}
		// After a repeated hour the clock is behind, and after a skipped one
		// several times lead to the same moment.
		if due := s.moment(clock); due.After(t) {
			return s.utc(due)
		}
	}
}

func (s CronSchedule) utc(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC()
}

// moment returns when the clocks in the time zone show the time of clock: the
// first time when they do so twice, and when they move when they skip it.
func (s CronSchedule) moment(clock time.Time) time.Time {
	shown := func(t time.Time) time.Time {
		_, offset := t.In(s.location).Zone()
		return t.UTC().Add(time.Duration(offset) * time.Second)
	}
	at := time.Date(clock.Year(), clock.Month(), clock.Day(), clock.Hour(), clock.Minute(), 0, 0, s.location)
	start, end := at.ZoneBounds()
	switch {
	case shown(at).After(clock): // Skipped, and at is after the change.
		return start
	case shown(at).Before(clock): // Skipped, and at is before the change.
		return end
	case start.IsZero():
		return at
	}
	// The same time by the clock before the latest change.
	before := start.Add(-time.Second)
	if earlier := at.Add(shown(at).Sub(at) - shown(before).Sub(before)); earlier.Before(start) && shown(earlier).Equal(clock) {
		return earlier
	}
	return at
}
