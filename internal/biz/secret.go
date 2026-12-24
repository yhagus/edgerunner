package biz

import (
	"errors"
	"log/slog"
)

// Secret is a decrypted credential. Printing or logging it gives a
// placeholder and encoding it fails; only Reveal returns the value. Call
// Reveal where the value enters the process or file that needs it, nowhere
// else.
type Secret struct {
	// reveal is a function because formatting packages print the contents of
	// unexported fields, but only the address of a function.
	reveal func() string
}

// NewSecret wraps a decrypted credential.
func NewSecret(value string) Secret {
	return Secret{reveal: func() string { return value }}
}

// Reveal returns the value in clear text, empty for the zero Secret.
func (s Secret) Reveal() string {
	if s.reveal == nil {
		return ""
	}
	return s.reveal()
}

func (s Secret) String() string { return "[REDACTED]" }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(s.String()) }

// MarshalText always fails, so JSON and other encoders report an error
// instead of writing the value or silently dropping it.
func (s Secret) MarshalText() ([]byte, error) {
	return nil, errors.New("a secret cannot be encoded")
}
