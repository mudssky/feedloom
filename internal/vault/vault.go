// Package vault provides AES-256-GCM authenticated encryption for persisted
// site credentials so secrets never enter logs or JobLoom payloads in plaintext.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const keySize = 32

var (
	// ErrInvalidKey is returned when the master key cannot be decoded to 32 bytes.
	ErrInvalidKey = errors.New("vault master key must decode to 32 bytes (base64 or hex)")
	// ErrDecryptFailed is returned when ciphertext is malformed or tampered.
	ErrDecryptFailed = errors.New("vault decrypt failed")
)

// Vault encrypts and decrypts arbitrary secret blobs using AES-256-GCM.
type Vault struct {
	aead cipher.AEAD
}

// New constructs a Vault from a 32-byte master key encoded as base64, hex, or raw 32 bytes.
func New(encodedKey string) (*Vault, error) {
	key, err := decodeKey(encodedKey)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	return &Vault{aead: aead}, nil
}

func decodeKey(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, ErrInvalidKey
	}
	if len(s) == keySize*2 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == keySize {
			return b, nil
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == keySize {
			return b, nil
		}
	}
	if len(s) == keySize {
		return []byte(s), nil
	}
	return nil, ErrInvalidKey
}

// Encrypt seals plaintext with a fresh random nonce and optional associated data.
func (v *Vault) Encrypt(plaintext, aad []byte) ([]byte, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	return v.aead.Seal(nonce, nonce, plaintext, aad), nil
}

// Decrypt authenticates and decrypts ciphertext produced by Encrypt.
func (v *Vault) Decrypt(ciphertext, aad []byte) ([]byte, error) {
	ns := v.aead.NonceSize()
	if len(ciphertext) < ns+v.aead.Overhead() {
		return nil, ErrDecryptFailed
	}
	nonce := ciphertext[:ns]
	body := ciphertext[ns:]
	plaintext, err := v.aead.Open(nil, nonce, body, aad)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	return plaintext, nil
}
