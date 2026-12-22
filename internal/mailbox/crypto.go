package mailbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const cipherPrefix = "v1:"

// Cipher encrypts mailbox credentials with AES-256-GCM.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher derives a 32-byte key from secret and returns an authenticated cipher.
func NewCipher(secret []byte) (*Cipher, error) {
	if len(secret) == 0 {
		return nil, errors.New("mail encryption key is empty")
	}
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return cipherPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (c *Cipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if !strings.HasPrefix(encoded, cipherPrefix) {
		return "", errors.New("unsupported mailbox credential format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encoded, cipherPrefix))
	if err != nil {
		return "", fmt.Errorf("decode mailbox credential: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("mailbox credential is truncated")
	}
	plain, err := c.aead.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt mailbox credential: %w", err)
	}
	return string(plain), nil
}

// LoadOrCreateKey returns a stable key for mailbox credential encryption.
// MAIL_SECRET_KEY takes precedence; otherwise a 32-byte random key is stored
// in keyFile (created with 0600 permissions) on first use.
func LoadOrCreateKey(secret, keyFile string) ([]byte, error) {
	if strings.TrimSpace(secret) != "" {
		return []byte(secret), nil
	}
	if strings.TrimSpace(keyFile) == "" {
		return nil, errors.New("MAIL_SECRET_KEY or MAIL_KEY_FILE is required")
	}
	raw, err := os.ReadFile(keyFile)
	if err == nil {
		key, err := parseKeyFile(string(raw))
		if err != nil {
			return nil, fmt.Errorf("read mail key %s: %w", keyFile, err)
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(keyFile), 0o700); err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(key)
	if err := os.WriteFile(keyFile, []byte(encoded+"\n"), 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func parseKeyFile(raw string) ([]byte, error) {
	value := strings.TrimSpace(raw)
	if key, err := base64.StdEncoding.DecodeString(value); err == nil && len(key) > 0 {
		return key, nil
	}
	if key, err := base64.RawStdEncoding.DecodeString(value); err == nil && len(key) > 0 {
		return key, nil
	}
	if key, err := hex.DecodeString(value); err == nil && len(key) > 0 {
		return key, nil
	}
	if len(value) > 0 {
		return []byte(value), nil
	}
	return nil, errors.New("mail key file is empty")
}
