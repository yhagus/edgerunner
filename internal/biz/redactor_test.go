package biz

import "testing"

// Whatever way a text is cut into pieces, no part of a secret is shown.
func TestRedactorHidesSecretsAcrossPieces(t *testing.T) {
	t.Parallel()
	r := NewRedactor(NewSecret("abcabcd"), NewSecret("line one\nline two"), NewSecret("short"), NewSecret(""), NewSecret("abcabcdef"), NewSecret("cdefgh"))
	for text, want := range map[string]string{
		"x abcabcabcd y":                   "x abc[REDACTED] y",
		"abcabcdef":                        "[REDACTED]",
		"abcab":                            "abcab",
		`{"key":"line one\nline two"}`:     `{"key":"[REDACTED]"}`,
		"line one\nline two and line one":  "[REDACTED] and line one",
		"a short text with nothing secret": "a short text with nothing secret",
	} {
		if got := r.Redact(text); got != want {
			t.Errorf("Redact(%q) = %q, want %q", text, got, want)
		}
		for cut := range len(text) {
			first, rest := r.Split(text[:cut])
			second, rest := r.Split(rest + text[cut:])
			if got := first + second + r.Redact(rest); got != want {
				t.Errorf("%q cut at %d shows %q, want %q", text, cut, got, want)
			}
		}
	}
	if text := "anything"; (Redactor{}).Redact(text) != text {
		t.Error("the zero Redactor changes a text")
	}
}
