package biz

import "time"

// databaseNow returns the time in the precision of the database, so that a
// value compares equal after a round trip.
func databaseNow() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }
