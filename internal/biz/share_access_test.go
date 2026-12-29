package biz

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestShareAccessRequiresLiveLinkAndMatchingSnapshot(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	valid := ShareAccess{LinkID: "link", SnapshotID: "snapshot", PublicAccessEnabled: true, ProjectSharingEnabled: true, PublisherAuthorized: true, SourceAvailable: true, ExpiresAt: &future}
	if !valid.Allows("snapshot", now) {
		t.Fatal("active link should allow its current snapshot")
	}
	cases := map[string]func(*ShareAccess){
		"missing link":      func(a *ShareAccess) { a.LinkID = "" },
		"missing snapshot":  func(a *ShareAccess) { a.SnapshotID = "" },
		"rollout disabled":  func(a *ShareAccess) { a.PublicAccessEnabled = false },
		"sharing disabled":  func(a *ShareAccess) { a.ProjectSharingEnabled = false },
		"publisher removed": func(a *ShareAccess) { a.PublisherAuthorized = false },
		"source deleted":    func(a *ShareAccess) { a.SourceAvailable = false },
		"revoked":           func(a *ShareAccess) { a.Revoked = true },
		"expired":           func(a *ShareAccess) { a.ExpiresAt = &now },
		"password requirement cannot yet be enforced": func(a *ShareAccess) { a.PasswordRequired = true },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			a := valid
			change(&a)
			if a.Allows("snapshot", now) {
				t.Fatal("access must be denied")
			}
		})
	}
	if valid.Allows("other", now) {
		t.Fatal("another snapshot must not be accessible")
	}
}

func TestShareExpiryRespectsProjectLimitsAndOwnership(t *testing.T) {
	settings := SharingSettings{Enabled: true, MaxExpiryDays: 30, AllowPermanent: true}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		days      int32
		owner, ok bool
	}{
		{"one day", 1, false, true}, {"seven days", 7, false, true}, {"thirty days", 30, false, true},
		{"above maximum", 90, true, false}, {"unsupported period", 2, true, false},
		{"owner permanent", 0, true, true}, {"member permanent", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expiry, ok := ShareExpiry(settings, tc.days, tc.owner, now)
			if ok != tc.ok {
				t.Fatalf("valid = %v, want %v", ok, tc.ok)
			}
			if ok && tc.days > 0 && (expiry == nil || !expiry.Equal(now.Add(time.Duration(tc.days)*24*time.Hour))) {
				t.Fatal("wrong expiry")
			}
			if ok && tc.days == 0 && expiry != nil {
				t.Fatal("permanent link has expiry")
			}
		})
	}
	settings.AllowPermanent = false
	if _, ok := ShareExpiry(settings, 0, true, now); ok {
		t.Fatal("project disallows permanent links")
	}
	settings.RequirePasswords = true
	if _, ok := ShareExpiry(settings, 7, true, now); !ok {
		t.Fatal("password policy must not prevent expiry validation")
	}
}

func TestPublishedReportContainsOnlyReviewedSummary(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	run := TestRun{ID: "run", ProjectID: "project", Status: TestRunStatus("passed"), ChatThreadID: "private-chat", Counts: TestCounts{Total: 4, Passed: 3, Failed: 1}, FinishedAt: &now}
	draft := PublicationDraft{ProjectID: "project", TestRunID: "run", PublisherID: "publisher", InternalName: "private-name", Title: "Reviewed title", Summary: "Reviewed summary", Reviewed: true, Revision: "revision"}
	report, ok := NewPublishedTestRunReport(run, draft, "revision", now)
	if !ok || report.Title != "Reviewed title" || report.Counts.Total != 4 || !report.PublishedAt.Equal(now) {
		t.Fatal("report did not preserve reviewed content and full counts")
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private-chat") || strings.Contains(string(data), "private-name") {
		t.Fatal("private data in report")
	}
	draft.Title = "changed"
	run.Counts.Total = 100
	if report.Title != "Reviewed title" || report.Counts.Total != 4 {
		t.Fatal("published content changed with its source")
	}
	if _, ok := NewPublishedTestRunReport(run, draft, "old-revision", now); ok {
		t.Fatal("stale review accepted")
	}
	draft.TestRunID = "other"
	if _, ok := NewPublishedTestRunReport(run, draft, "revision", now); ok {
		t.Fatal("draft for another run accepted")
	}
	draft.TestRunID = "run"
	run.Status = TestRunStatus("running")
	if _, ok := NewPublishedTestRunReport(run, draft, "revision", now); ok {
		t.Fatal("unfinished run accepted")
	}
}
