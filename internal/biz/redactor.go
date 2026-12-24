package biz

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// minRedactedSecret is the shortest secret a Redactor hides. Hiding shorter
// ones would garble ordinary words and thereby tell which they are.
const minRedactedSecret = 6

// Redactor hides known secrets in texts of a runner before anybody sees them.
// It finds them as they are and as part of JSON, not in other encodings. The
// zero value hides nothing.
type Redactor struct {
	secrets  []string
	replacer *strings.Replacer
}

// NewRedactor returns a Redactor for the given secrets.
func NewRedactor(secrets ...Secret) Redactor {
	var values []string
	for _, secret := range secrets {
		value := secret.Reveal()
		if len(value) < minRedactedSecret {
			continue
		}
		values = append(values, value)
		if encoded, err := json.Marshal(value); err == nil {
			values = append(values, string(encoded[1:len(encoded)-1]))
		}
	}
	// The longest first, for secrets that contain others.
	slices.SortFunc(values, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b)) })
	values = slices.Compact(values)
	pairs := make([]string, 0, 2*len(values))
	for _, value := range values {
		pairs = append(pairs, value, NewSecret(value).String())
	}
	return Redactor{secrets: values, replacer: strings.NewReplacer(pairs...)}
}

// Redact returns text without the secrets.
func (r Redactor) Redact(text string) string {
	if r.replacer == nil {
		return text
	}
	return r.replacer.Replace(text)
}

// Split redacts the start of a text that goes on. It returns the part that is
// safe to show, and a rest that could be the beginning of a secret, to put in
// front of the next piece.
func (r Redactor) Split(text string) (safe, rest string) {
	cut := len(text)
	for _, secret := range r.secrets {
		for n := min(len(secret)-1, len(text)); n > len(text)-cut; n-- {
			if strings.HasSuffix(text, secret[:n]) {
				cut = len(text) - n
				break
			}
		}
	}
	// A complete secret must not be cut in two.
	for moved := true; moved; {
		moved = false
		for _, secret := range r.secrets {
			from := max(0, cut-len(secret)+1)
			if i := strings.Index(text[from:], secret); i >= 0 && from+i < cut {
				cut, moved = from+i, true
			}
		}
	}
	return r.Redact(text[:cut]), text[cut:]
}
