package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// ClipItem represents a single synchronized clipboard item.
type ClipItem struct {
	ID               string    `json:"id"`
	DeviceID         string    `json:"device_id"`
	DeviceName       string    `json:"device_name"`
	Timestamp        time.Time `json:"timestamp"`
	EncryptedPayload string    `json:"encrypted_payload"` // Base64 AES-GCM ciphertext
	ContentHash      string    `json:"content_hash"`      // SHA-256 for loop prevention
	ContentType      string    `json:"content_type"`      // "text", "link", "code"
	Transport        string    `json:"transport"`         // "server", "lan", "bluetooth"
}

// ComputeHash generates a SHA-256 hex digest of plaintext.
func ComputeHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// DetectContentType inspects plaintext to categorize content.
func DetectContentType(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return "link"
	}
	keywords := []string{"func ", "def ", "class ", "import ", "const ", "var ", "let ", "package ", "SELECT ", "CREATE "}
	for _, kw := range keywords {
		if strings.Contains(text, kw) && strings.Contains(text, "\n") {
			return "code"
		}
	}
	return "text"
}

// ToJSON serializes ClipItem into JSON bytes.
func (c *ClipItem) ToJSON() ([]byte, error) {
	return json.Marshal(c)
}

// FromJSON deserializes JSON bytes into ClipItem.
func FromJSON(data []byte) (*ClipItem, error) {
	var item ClipItem
	err := json.Unmarshal(data, &item)
	return &item, err
}
