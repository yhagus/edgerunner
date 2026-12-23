package biz

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// OutboxState is the delivery state of an outbox event.
type OutboxState string

const (
	OutboxPending    OutboxState = "pending"    // committed, waiting for handoff to the queue
	OutboxQueued     OutboxState = "queued"     // its ID was handed to the queue
	OutboxProcessing OutboxState = "processing" // claimed by one worker until the claim expires
	OutboxDelivered  OutboxState = "delivered"
	OutboxExpired    OutboxState = "expired" // its content went stale before delivery
	OutboxFailed     OutboxState = "failed"  // delivery gave up
)

// OutboxMessage is a delivery request recorded with a business change.
// Payload holds the sensitive content and is stored only encrypted.
type OutboxMessage struct {
	Kind    string
	Payload []byte
	// ExpiresAt marks when the content, such as a link, stops being valid.
	// The zero value never expires.
	ExpiresAt time.Time
}

// OutboxRecord is an outbox event as stored, with its payload encrypted.
type OutboxRecord struct {
	ID         string
	Kind       string
	Ciphertext []byte
	Attempts   int
	ExpiresAt  time.Time
	CreatedAt  time.Time
}

// OutboxWriter records events inside the caller's business transaction.
// Data packages give it to producers together with their business writer.
type OutboxWriter interface {
	InsertOutboxEvent(context.Context, OutboxRecord) error
}

// Outbox encrypts delivery requests for storage with a key kept apart from
// token signing secrets.
type Outbox struct{ cipher *SecretCipher }

// NewOutbox returns an Outbox encrypting with a 32-byte key.
func NewOutbox(key []byte) (*Outbox, error) {
	c, err := NewSecretCipher(key)
	if err != nil {
		return nil, fmt.Errorf("outbox: %w", err)
	}
	return &Outbox{cipher: c}, nil
}

// Record encrypts m and writes it as a pending event through w, returning its ID.
// The event commits or rolls back with the transaction behind w.
func (o *Outbox) Record(ctx context.Context, w OutboxWriter, m OutboxMessage) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	r := OutboxRecord{ID: id.String(), Kind: m.Kind, ExpiresAt: m.ExpiresAt, CreatedAt: time.Now().UTC()}
	r.Ciphertext = o.cipher.Seal(r.ID, m.Payload)
	if err := w.InsertOutboxEvent(ctx, r); err != nil {
		return "", err
	}
	return r.ID, nil
}
