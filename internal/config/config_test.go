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
