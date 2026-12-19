package auth

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
)

func TestArgon2idPasswordHashAndVerify(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatalf("expected weak password error")
	}

	hash, err := HashPassword("Sup3rS3cretPass!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=2,p=1$") {
		t.Fatalf("unexpected argon2id hash prefix: %s", hash)
	}

	ok, err := VerifyPassword("Sup3rS3cretPass!", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword expected true, got ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("WrongPassword123", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword wrong pass expected false, got ok=%v err=%v", ok, err)
	}

	// Ensure two hashes of the same password use unique salts
	hash2, err := HashPassword("Sup3rS3cretPass!")
	if err != nil {
		t.Fatalf("HashPassword 2 failed: %v", err)
	}
	if hash == hash2 {
		t.Fatalf("expected unique salt per hash")
	}
}

func TestTokenGenerationAndHashing(t *testing.T) {
	plain, digest, prefix, err := GenerateToken(PrefixAgentToken, 32)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if !strings.HasPrefix(plain, PrefixAgentToken) {
		t.Fatalf("expected prefix %s, got %s", PrefixAgentToken, plain)
	}
	if !strings.HasPrefix(plain, prefix) {
		t.Fatalf("display prefix %s must prefix plaintext %s", prefix, plain)
	}
	if len(digest) != 64 {
		t.Fatalf("expected 64-char sha256 hex digest, got %d", len(digest))
	}
	if HashToken(plain) != digest {
		t.Fatalf("HashToken mismatch")
	}
}

func TestOAuthStateSigningAndPKCE(t *testing.T) {
	cfg := config.Config{
		PublicURL:          "https://flow.example.com",
		StateSigningSecret: []byte("test-signing-secret-32-bytes-long"),
		GitHub: config.OAuthProviderConfig{
			DisplayName:  "GitHub",
			ClientID:     "gh-id",
			ClientSecret: "gh-secret",
		},
	}
	mgr := NewOAuthManager(cfg)

	providers := mgr.ListProviders()
	if len(providers) != 1 || providers[0].ID != model.OAuthProviderGitHub {
		t.Fatalf("unexpected providers: %+v", providers)
	}

	state, nonce, verifier, err := GeneratePKCE()
	if err != nil || state == "" || nonce == "" || verifier == "" {
		t.Fatalf("GeneratePKCE failed: %v", err)
	}

	authURL, err := mgr.AuthCodeURL(t.Context(), model.OAuthProviderGitHub, state, nonce, verifier)
	if err != nil {
		t.Fatalf("AuthCodeURL failed: %v", err)
	}
	if !strings.Contains(authURL, "code_challenge_method=S256") || !strings.Contains(authURL, "code_challenge="+PKCEChallengeS256(verifier)) {
		t.Fatalf("AuthCodeURL missing PKCE S256: %s", authURL)
	}

	now := time.Now()
	payload := OAuthStatePayload{
		Provider:  model.OAuthProviderGitHub,
		Mode:      "login",
		State:     state,
		Nonce:     nonce,
		Verifier:  verifier,
		ExpiresAt: now.Add(5 * time.Minute).Unix(),
	}
	encoded, err := mgr.EncodeState(payload)
	if err != nil {
		t.Fatalf("EncodeState failed: %v", err)
	}
	decoded, err := mgr.DecodeState(encoded, now)
	if err != nil {
		t.Fatalf("DecodeState failed: %v", err)
	}
	if decoded.State != state || decoded.Verifier != verifier || decoded.Mode != "login" {
		t.Fatalf("decoded payload mismatch: %+v", decoded)
	}

	// Tampered cookie rejected
	if _, err := mgr.DecodeState(encoded+"x", now); err == nil {
		t.Fatalf("tampered state must fail")
	}
	// Expired cookie rejected
	if _, err := mgr.DecodeState(encoded, now.Add(10*time.Minute)); err == nil {
		t.Fatalf("expired state must fail")
	}
}

func TestKeyRateLimiter(t *testing.T) {
	rl := NewKeyRateLimiter(rate.Every(time.Second), 2, time.Minute)
	now := time.Now()

	if !rl.AllowAt("1.2.3.4", now) {
		t.Fatalf("1st request should pass")
	}
	if !rl.AllowAt("1.2.3.4", now) {
		t.Fatalf("2nd burst request should pass")
	}
	if rl.AllowAt("1.2.3.4", now) {
		t.Fatalf("3rd immediate request should be rate limited")
	}
	// Different IP is unaffected
	if !rl.AllowAt("5.6.7.8", now) {
		t.Fatalf("different IP should pass")
	}
	// After 1 second, token refills
	if !rl.AllowAt("1.2.3.4", now.Add(time.Second)) {
		t.Fatalf("request after refill should pass")
	}
}
