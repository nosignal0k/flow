package config

import (
	"net/netip"
	"testing"
)

func TestLoadDefaultsAndTrustedProxies(t *testing.T) {
	t.Setenv("FLOW_PUBLIC_URL", "https://flow.example.com/")
	t.Setenv("FLOW_DEFAULT_TIMEZONE", "UTC")
	t.Setenv("FLOW_TRUSTED_PROXIES", "127.0.0.1,::1,10.0.0.0/8")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.PublicURL != "https://flow.example.com" {
		t.Fatalf("expected trimmed PublicURL, got %q", cfg.PublicURL)
	}
	if !cfg.ForceSecureCookie {
		t.Fatalf("expected ForceSecureCookie=true for https PublicURL")
	}
	if !cfg.IsTrustedProxy(netip.MustParseAddr("127.0.0.1")) {
		t.Fatalf("127.0.0.1 should be trusted")
	}
	if !cfg.IsTrustedProxy(netip.MustParseAddr("10.2.3.4")) {
		t.Fatalf("10.2.3.4 should be trusted")
	}
	if cfg.IsTrustedProxy(netip.MustParseAddr("8.8.8.8")) {
		t.Fatalf("8.8.8.8 must not be trusted")
	}
}

func TestLoadRejectsBadTimezoneAndURL(t *testing.T) {
	t.Setenv("FLOW_DEFAULT_TIMEZONE", "Invalid/Zone")
	if _, err := Load(); err == nil {
		t.Fatalf("expected error for invalid timezone")
	}
	t.Setenv("FLOW_DEFAULT_TIMEZONE", "UTC")
	t.Setenv("FLOW_PUBLIC_URL", "ftp://bad")
	if _, err := Load(); err == nil {
		t.Fatalf("expected error for invalid PublicURL scheme")
	}
}

func TestLoadStateSigningSecretAliases(t *testing.T) {
	t.Setenv("FLOW_STATE_SIGNING_SECRET", "")
	t.Setenv("FLOW_STATE_SECRET", "legacy-secret-value")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load legacy FLOW_STATE_SECRET: %v", err)
	}
	if string(cfg.StateSigningSecret) != "legacy-secret-value" {
		t.Fatalf("expected legacy secret, got %q", string(cfg.StateSigningSecret))
	}

	t.Setenv("FLOW_STATE_SIGNING_SECRET", "primary-signing-secret")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load primary FLOW_STATE_SIGNING_SECRET: %v", err)
	}
	if string(cfg.StateSigningSecret) != "primary-signing-secret" {
		t.Fatalf("expected primary signing secret to take precedence, got %q", string(cfg.StateSigningSecret))
	}
}
