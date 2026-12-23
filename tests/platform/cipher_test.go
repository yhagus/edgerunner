package platform_test

import (
	"bytes"
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const (
	rowID      = "01930000-0000-7000-8000-00000000000a"
	otherRowID = "01930000-0000-7000-8000-00000000000b"
)

func TestSecretCipher(t *testing.T) {
	t.Parallel()
	secrets, err := biz.NewSecretCipher(support.SecretsKey())
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("glpat-an-access-token")
	sealed := secrets.Seal(rowID, plaintext)
	if bytes.Contains(sealed, plaintext) {
		t.Error("sealed value contains the plaintext")
	}
	if opened, err := secrets.Open(rowID, sealed); err != nil || !bytes.Equal(opened, plaintext) {
		t.Errorf("Open(Seal(%q)) = %q, %v", plaintext, opened, err)
	}
	if again := secrets.Seal(rowID, plaintext); bytes.Equal(again, sealed) {
		t.Error("sealing twice gave the same ciphertext")
	}

	otherKey := support.SecretsKey()
	otherKey[0] ^= 1
	stranger, err := biz.NewSecretCipher(otherKey)
	if err != nil {
		t.Fatal(err)
	}
	flip := func(i int) []byte {
		tampered := slices.Clone(sealed)
		tampered[i] ^= 1
		return tampered
	}
	for _, tc := range []struct {
		name   string
		cipher *biz.SecretCipher
		row    string
		sealed []byte
	}{
		{"moved to another row", secrets, otherRowID, sealed},
		{"nonce changed", secrets, rowID, flip(0)},
		{"ciphertext changed", secrets, rowID, flip(len(sealed) / 2)},
		{"tag changed", secrets, rowID, flip(len(sealed) - 1)},
		{"truncated", secrets, rowID, sealed[:len(sealed)-1]},
		{"shorter than a nonce", secrets, rowID, sealed[:4]},
		{"empty", secrets, rowID, nil},
		{"another key", stranger, rowID, sealed},
	} {
		if opened, err := tc.cipher.Open(tc.row, tc.sealed); err == nil || opened != nil {
			t.Errorf("%s: Open = %q, %v, want an error", tc.name, opened, err)
		}
	}

	for _, size := range []int{0, 16, 31, 33} {
		if _, err := biz.NewSecretCipher(make([]byte, size)); err == nil {
			t.Errorf("NewSecretCipher accepted a %d-byte key", size)
		}
	}
}
