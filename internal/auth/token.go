package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

const (
	PrefixPersonalToken = "flow_pat_"
	PrefixAgentToken    = "flow_agt_"
	PrefixInviteToken   = "flow_inv_"
	PrefixSessionToken  = "flow_ses_"
)

// GenerateToken produces a high-entropy URL-safe plaintext token with prefix, its SHA-256 hex digest,
// and a short display prefix suitable for storage in api_tokens.token_prefix.
func GenerateToken(prefix string, numBytes int) (plaintext string, sha256Hex string, displayPrefix string, err error) {
	if numBytes < 24 {
		numBytes = 32
	}
	raw := make([]byte, numBytes)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", fmt.Errorf("generate random token: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	plaintext = prefix + encoded
	sha256Hex = HashToken(plaintext)
	displayLen := len(prefix) + 6
	if displayLen > len(plaintext) {
		displayLen = len(plaintext)
	}
	displayPrefix = plaintext[:displayLen]
	return plaintext, sha256Hex, displayPrefix, nil
}

// HashToken returns the lowercase hex-encoded SHA-256 digest of a bearer, session, or invite token.
func HashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
