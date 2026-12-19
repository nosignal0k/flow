package webhook

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	ErrBlockedURL      = errors.New("webhook URL is blocked by SSRF security policy")
	ErrRedirectBlocked = errors.New("HTTP redirects are blocked for webhook deliveries")
)

var blockedExtraPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // "This network" (RFC 1122; e.g. 0.0.0.1 / ::ffff:0.0.0.1)
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT (RFC 6598 / Tailscale)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF Protocol Assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // Benchmark testing
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / Broadcast
	netip.MustParsePrefix("::/96"),           // Deprecated IPv4-compatible IPv6 (e.g. ::127.0.0.1)
	netip.MustParsePrefix("100::/64"),        // IPv6 discard
	netip.MustParsePrefix("2001::/32"),       // Teredo tunneling
	netip.MustParsePrefix("2001:db8::/32"),   // IPv6 documentation
	netip.MustParsePrefix("2002::/16"),       // 6to4 tunneling (e.g. 2002:7f00:0001::)
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 well-known prefix
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use prefix (RFC 8215)
}

// Resolver abstracts DNS resolution for testing DNS-rebinding defenses deterministically.
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// IsBlockedIP reports whether addr is a non-public, loopback, private, link-local, CGNAT,
// unspecified, multicast, or IPv4-mapped private address that must be blocked by SSRF defense.
func IsBlockedIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	// Always unmap IPv4-mapped IPv6 addresses (e.g., ::ffff:127.0.0.1, ::ffff:169.254.169.254)!
	addr = addr.Unmap()

	if addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() {
		return true
	}

	// Also reject IPv4-compatible/6to4/NAT64 embedded private ranges and reserved prefixes.
	for _, p := range blockedExtraPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// ValidateURL verifies webhook URL syntax, scheme policy (HTTPS by default; HTTP only if allowPrivate),
// and rejects literal private/loopback/local hosts before storage.
func ValidateURL(rawURL string, allowPrivate bool) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 2048 {
		return nil, fmt.Errorf("%w: URL must be 1-2048 characters", ErrBlockedURL)
	}
	for _, r := range rawURL {
		if r < 0x20 || r == 0x7f {
			return nil, fmt.Errorf("%w: URL contains control characters", ErrBlockedURL)
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid URL", ErrBlockedURL)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: credentials in webhook URL are not allowed", ErrBlockedURL)
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
		// Allowed
	case "http":
		if !allowPrivate {
			return nil, fmt.Errorf("%w: only https:// webhook URLs are allowed (set FLOW_WEBHOOK_ALLOW_PRIVATE_URLS=true for private HTTP)", ErrBlockedURL)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported URL scheme %q", ErrBlockedURL, u.Scheme)
	}

	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	trimmedHost := strings.TrimRight(host, ".")
	if trimmedHost == "" {
		return nil, fmt.Errorf("%w: missing host", ErrBlockedURL)
	}

	if !allowPrivate {
		if trimmedHost == "localhost" || strings.HasSuffix(trimmedHost, ".localhost") ||
			strings.HasSuffix(trimmedHost, ".local") || strings.HasSuffix(trimmedHost, ".internal") {
			return nil, fmt.Errorf("%w: local/internal host %q is blocked", ErrBlockedURL, host)
		}
		if addr, err := netip.ParseAddr(trimmedHost); err == nil {
			if IsBlockedIP(addr) {
				return nil, fmt.Errorf("%w: private or non-public IP %q is blocked", ErrBlockedURL, host)
			}
		}
	}
	return u, nil
}

// NewSafeHTTPClient returns an http.Client hardened against SSRF, DNS rebinding, and redirect bypasses:
//   - Resolves DNS inside DialContext, verifies ALL returned IPs against IsBlockedIP (unless allowPrivate),
//     and dials ONLY the validated IP directly (no second DNS lookup).
//   - Blocks all HTTP redirects via CheckRedirect.
//   - Enforces a 10-second total timeout.
func NewSafeHTTPClient(allowPrivate bool, resolver Resolver) *http.Client {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	transport := &http.Transport{
		Proxy:               nil, // Ignore ambient HTTP_PROXY to prevent proxy-based SSRF bypass
		MaxIdleConns:        20,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, fmt.Errorf("%w: bad dial address %q", ErrBlockedURL, address)
			}

			// Direct IP literal?
			if addr, parseErr := netip.ParseAddr(host); parseErr == nil {
				if !allowPrivate && IsBlockedIP(addr) {
					return nil, fmt.Errorf("%w: blocked target IP %s", ErrBlockedURL, addr.String())
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(addr.Unmap().String(), port))
			}

			ips, err := resolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("resolve webhook host %q: %w", host, err)
			}

			var validated []netip.Addr
			for _, ipAddr := range ips {
				addr, ok := netip.AddrFromSlice(ipAddr.IP)
				if !ok {
					continue
				}
				addr = addr.Unmap()
				if !allowPrivate && IsBlockedIP(addr) {
					// Reject if ANY resolved record points to a blocked/private IP (anti DNS-rebinding!)
					return nil, fmt.Errorf("%w: resolved blocked IP %s for host %q", ErrBlockedURL, addr.String(), host)
				}
				validated = append(validated, addr)
			}
			if len(validated) == 0 {
				return nil, fmt.Errorf("%w: no valid public IPs resolved for %q", ErrBlockedURL, host)
			}

			// Dial ONLY the validated IP directly so DNS cannot rebind between check and connect!
			var lastErr error
			for _, addr := range validated {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(addr.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}

	return &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return ErrRedirectBlocked
		},
	}
}
