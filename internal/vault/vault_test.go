package vault_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/mudssky/feedloom/internal/vault"
)

func TestVaultRoundTripAndTamperRejection(t *testing.T) {
	rawKey := bytes.Repeat([]byte{0x42}, 32)
	b64Key := base64.StdEncoding.EncodeToString(rawKey)
	hexKey := hex.EncodeToString(rawKey)

	v1, err := vault.New(b64Key)
	if err != nil {
		t.Fatalf("New(b64) error = %v", err)
	}
	v2, err := vault.New(hexKey)
	if err != nil {
		t.Fatalf("New(hex) error = %v", err)
	}

	aad := []byte("account-id-1")
	plain := []byte(`{"cookie":"session=demo"}`)

	c1, err := v1.Encrypt(plain, aad)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	c2, err := v1.Encrypt(plain, aad)
	if err != nil {
		t.Fatalf("Encrypt() second error = %v", err)
	}
	if bytes.Equal(c1, c2) {
		t.Fatal("expected random nonces to produce distinct ciphertexts")
	}

	got, err := v2.Decrypt(c1, aad)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("Decrypt() = %q, want %q", got, plain)
	}

	// Wrong AAD must fail.
	if _, err := v1.Decrypt(c1, []byte("other-account")); !errors.Is(err, vault.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on wrong AAD, got %v", err)
	}

	// Bit flip in ciphertext must fail.
	tampered := append([]byte(nil), c1...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := v1.Decrypt(tampered, aad); !errors.Is(err, vault.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on tampered payload, got %v", err)
	}
}

func TestVaultRejectsInvalidKey(t *testing.T) {
	if _, err := vault.New("too-short"); !errors.Is(err, vault.ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
}
