package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
)

// E2EESecurity handles client-side end-to-end encryption using AES-256-GCM.
type E2EESecurity struct {
	key []byte
}

// NewE2EESecurity derives a 256-bit AES key from a user passphrase using SHA-256 rounds.
func NewE2EESecurity(passphrase string) *E2EESecurity {
	salt := []byte("omniclip_e2ee_salt_v1")
	// Iterative key derivation
	h := sha256.New()
	key := []byte(passphrase)
	for i := 0; i < 50000; i++ {
		h.Reset()
		h.Write(key)
		h.Write(salt)
		key = h.Sum(nil)
	}
	return &E2EESecurity{key: key}
}

// Encrypt encrypts plaintext using AES-256-GCM and returns a base64 string (nonce + ciphertext).
func (e *E2EESecurity) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := aesGCM.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts a base64 string (nonce + ciphertext) back to plaintext.
func (e *E2EESecurity) Decrypt(encryptedB64 string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encryptedB64)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := aesGCM.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}
