package biz

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// SecretCipher encrypts values for storage in one database row. It is safe
// for concurrent use.
type SecretCipher struct{ aead cipher.AEAD }

// NewSecretCipher returns a SecretCipher using AES-256-GCM with a 32-byte
// key.
func NewSecretCipher(key []byte) (*SecretCipher, error) {
	if len(key) != 32 {
		return nil, errors.New("encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &SecretCipher{aead: aead}, nil
}

// Seal encrypts plaintext and binds it to rowID, so the result cannot be
// moved to another row. A table with several encrypted columns passes
// "<row ID>:<column>" instead, which also keeps the columns apart.
func (c *SecretCipher) Seal(rowID string, plaintext []byte) []byte {
	nonce := make([]byte, c.aead.NonceSize(), c.aead.NonceSize()+len(plaintext)+c.aead.Overhead())
	rand.Read(nonce) // Never returns an error.
	return c.aead.Seal(nonce, nonce, plaintext, []byte(rowID))
}

// Open decrypts what Seal returned for the same rowID. It fails when the
// value was altered, belongs to another row or was sealed with another key.
func (c *SecretCipher) Open(rowID string, sealed []byte) ([]byte, error) {
	n := c.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("encrypted value too short")
	}
	plaintext, err := c.aead.Open(nil, sealed[:n], sealed[n:], []byte(rowID))
	if err != nil {
		return nil, fmt.Errorf("decrypt value: %w", err)
	}
	return plaintext, nil
}
