package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// OAuthProviderConfig configures a single OAuth2 / OIDC identity provider.
type OAuthProviderConfig struct {
	DisplayName  string
	IssuerURL    string // Used for generic OIDC
	TenantID     string // Used for Microsoft (default: common)
	ClientID     string
	ClientSecret string
}

// Config holds all runtime settings loaded from environment variables.
type Config struct {
	DatabaseURL         string
	ListenAddr          string
	PublicURL           string
	DefaultTimezone     string
	TrustedProxies      []netip.Prefix
	AllowedOrigins      []string
	SessionCookieName   string
	SessionTTL          time.Duration
	ForceSecureCookie   bool
	StateSigningSecret  []byte // HMAC-SHA256 secret for ephemeral OAuth state cookies
	WebhookAllowPrivate bool

	OIDC      OAuthProviderConfig
	Google    OAuthProviderConfig
	Microsoft OAuthProviderConfig
	GitHub    OAuthProviderConfig
}

// Load parses configuration from environment variables with safe production defaults.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:       strings.TrimSpace(os.Getenv("FLOW_DATABASE_URL")),
		ListenAddr:        envOrDefault("FLOW_LISTEN_ADDR", "127.0.0.1:8080"),
		PublicURL:         strings.TrimRight(strings.TrimSpace(envOrDefault("FLOW_PUBLIC_URL", "http://localhost:8080")), "/"),
		DefaultTimezone:   envOrDefault("FLOW_DEFAULT_TIMEZONE", "Asia/Shanghai"),
		SessionCookieName: envOrDefault("FLOW_SESSION_COOKIE_NAME", "flow_session"),
		SessionTTL:        30 * 24 * time.Hour,
	}

	if _, err := time.LoadLocation(cfg.DefaultTimezone); err != nil {
		return Config{}, fmt.Errorf("invalid FLOW_DEFAULT_TIMEZONE %q: %w", cfg.DefaultTimezone, err)
	}

	if cfg.PublicURL != "" {
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return Config{}, fmt.Errorf("invalid FLOW_PUBLIC_URL %q", cfg.PublicURL)
		}
		if u.Scheme == "https" {
			cfg.ForceSecureCookie = true
		}
	}

	if v := strings.TrimSpace(os.Getenv("FLOW_FORCE_SECURE_COOKIE")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid FLOW_FORCE_SECURE_COOKIE %q: %w", v, err)
		}
		cfg.ForceSecureCookie = b
	}

	if v := strings.TrimSpace(os.Getenv("FLOW_SESSION_TTL_HOURS")); v != "" {
		hours, err := strconv.Atoi(v)
		if err != nil || hours <= 0 {
			return Config{}, fmt.Errorf("invalid FLOW_SESSION_TTL_HOURS %q", v)
		}
		cfg.SessionTTL = time.Duration(hours) * time.Hour
	}

	if v := strings.TrimSpace(os.Getenv("FLOW_WEBHOOK_ALLOW_PRIVATE_URLS")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid FLOW_WEBHOOK_ALLOW_PRIVATE_URLS %q: %w", v, err)
		}
		cfg.WebhookAllowPrivate = b
	} else if v := strings.TrimSpace(os.Getenv("FLOW_WEBHOOK_ALLOW_PRIVATE_NETS")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid FLOW_WEBHOOK_ALLOW_PRIVATE_NETS %q: %w", v, err)
		}
		cfg.WebhookAllowPrivate = b
	}

	proxiesRaw := envOrDefault("FLOW_TRUSTED_PROXIES", "127.0.0.1,::1,172.16.0.0/12")
	prefixes, err := parseTrustedProxies(proxiesRaw)
	if err != nil {
		return Config{}, fmt.Errorf("invalid FLOW_TRUSTED_PROXIES: %w", err)
	}
	cfg.TrustedProxies = prefixes

	if originsRaw := strings.TrimSpace(os.Getenv("FLOW_ALLOWED_ORIGINS")); originsRaw != "" {
		for _, part := range strings.Split(originsRaw, ",") {
			o := strings.TrimRight(strings.TrimSpace(part), "/")
			if o != "" {
				cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
			}
		}
	}

	if secret := strings.TrimSpace(os.Getenv("FLOW_STATE_SIGNING_SECRET")); secret != "" {
		cfg.StateSigningSecret = []byte(secret)
	} else if secret := strings.TrimSpace(os.Getenv("FLOW_STATE_SECRET")); secret != "" {
		cfg.StateSigningSecret = []byte(secret)
	} else {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return Config{}, fmt.Errorf("generate ephemeral state secret: %w", err)
		}
		cfg.StateSigningSecret = []byte(hex.EncodeToString(buf))
	}

	cfg.OIDC = OAuthProviderConfig{
		DisplayName:  envOrDefault("FLOW_OIDC_DISPLAY_NAME", "SSO"),
		IssuerURL:    strings.TrimSpace(os.Getenv("FLOW_OIDC_ISSUER_URL")),
		ClientID:     strings.TrimSpace(os.Getenv("FLOW_OIDC_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("FLOW_OIDC_CLIENT_SECRET")),
	}
	cfg.Google = OAuthProviderConfig{
		DisplayName:  "Google",
		ClientID:     strings.TrimSpace(os.Getenv("FLOW_GOOGLE_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("FLOW_GOOGLE_CLIENT_SECRET")),
	}
	cfg.Microsoft = OAuthProviderConfig{
		DisplayName:  "Microsoft",
		TenantID:     envOrDefault("FLOW_MICROSOFT_TENANT_ID", "common"),
		ClientID:     strings.TrimSpace(os.Getenv("FLOW_MICROSOFT_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("FLOW_MICROSOFT_CLIENT_SECRET")),
	}
	cfg.GitHub = OAuthProviderConfig{
		DisplayName:  "GitHub",
		ClientID:     strings.TrimSpace(os.Getenv("FLOW_GITHUB_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("FLOW_GITHUB_CLIENT_SECRET")),
	}

	return cfg, nil
}

// IsTrustedProxy reports whether ip falls within any configured TrustedProxies CIDR/IP.
func (c Config) IsTrustedProxy(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	for _, p := range c.TrustedProxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		s := strings.TrimSpace(item)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return nil, fmt.Errorf("parse CIDR %q: %w", s, err)
			}
			out = append(out, p)
			continue
		}
		addr, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("parse IP %q: %w", s, err)
		}
		addr = addr.Unmap()
		bits := 32
		if addr.Is6() {
			bits = 128
		}
		out = append(out, netip.PrefixFrom(addr, bits))
	}
	return out, nil
}
