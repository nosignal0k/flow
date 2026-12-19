package webhook

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const SecretPrefix = "whsec_"

// GenerateSecret creates a 256-bit cryptographically random webhook signing secret.
func GenerateSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate webhook secret: %w", err)
	}
	return SecretPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// MaskSecret returns a masked display preview preserving only the prefix and last 4 characters.
func MaskSecret(secret string) string {
	if len(secret) <= 4 {
		return SecretPrefix + "••••"
	}
	return SecretPrefix + "••••" + secret[len(secret)-4:]
}

// Sign computes the canonical X-Flow-Signature header value:
// sha256=<hex(HMAC-SHA256(secret, "<unix_timestamp>.<raw_body>"))>.
func Sign(secret string, timestamp int64, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Verify checks an incoming X-Flow-Signature header in constant time.
func Verify(secret string, timestamp int64, rawBody []byte, header string) bool {
	if !strings.HasPrefix(header, "sha256=") {
		return false
	}
	expected := Sign(secret, timestamp, rawBody)
	return hmac.Equal([]byte(header), []byte(expected))
}
