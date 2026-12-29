package biz_test

import (
	"testing"

	"edgerunner/internal/biz"
)

func TestCheckPublicationText(t *testing.T) {
	checks := biz.CheckPublicationText(map[string]string{
		"title":          "A safe title",
		"summary":        "token: abc123 and person@example.com",
		"limitations":    "See https://localhost/private",
		"recommendation": "contains xy",
	}, []string{"xy"})
	if len(checks) != 3 {
		t.Fatalf("got %#v", checks)
	}
	for _, check := range checks {
		if check.Section == "title" {
			t.Fatal("safe field was flagged")
		}
		if check.Section == "recommendation" && !check.Blocked {
			t.Fatal("short known secret was not blocked")
		}
		if check.Section == "limitations" && !check.Blocked {
			t.Fatal("internal URL was not blocked")
		}
		if check.Section == "summary" && !check.Blocked {
			t.Fatal("token was not blocked")
		}
	}
}
