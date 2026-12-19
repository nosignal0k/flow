package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/mcp"
	"github.com/nosignal0k/flow/internal/service"
)

type ctxKey int

const (
	ctxKeyPrincipal ctxKey = iota + 1
	ctxKeyMeta
	ctxKeySecure
)

func principalFromCtx(ctx context.Context) (*service.Principal, bool) {
	p, ok := ctx.Value(ctxKeyPrincipal).(*service.Principal)
	return p, ok && p != nil
}

func metaFromCtx(ctx context.Context) service.RequestMeta {
	if m, ok := ctx.Value(ctxKeyMeta).(service.RequestMeta); ok {
		return m
	}
	return service.RequestMeta{}
}

func isSecureFromCtx(ctx context.Context) bool {
	if b, ok := ctx.Value(ctxKeySecure).(bool); ok {
		return b
	}
	return false
}

// securityHeadersMiddleware adds hardened security headers and path-appropriate CSP.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

		switch {
		case strings.HasPrefix(r.URL.Path, "/api/docs"):
			// Allow Huma interactive OpenAPI docs UI assets
			h.Set("Content-Security-Policy", "default-src 'self' https:; script-src 'self' 'unsafe-inline' https:; style-src 'self' 'unsafe-inline' https:; img-src 'self' data: https:; frame-ancestors 'none'")
		case strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/"):
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		default:
			// Frontend SPA (allows small inline anti-FOUC theme init script in index.html)
			h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		}
		next.ServeHTTP(w, r)
	})
}

func extractRemoteIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}

func (s *Server) clientMetaMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteAddr := extractRemoteIP(r)
		trusted := s.cfg.IsTrustedProxy(remoteAddr)

		clientIP := ""
		if remoteAddr.IsValid() {
			clientIP = remoteAddr.String()
		}
		if trusted {
			if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
				parts := strings.Split(xff, ",")
				if first := strings.TrimSpace(parts[0]); first != "" {
					clientIP = first
				}
			} else if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				clientIP = xri
			}
		}

		secure := r.TLS != nil || s.cfg.ForceSecureCookie
		if !secure && trusted && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
			secure = true
		}

		ctx := context.WithValue(r.Context(), ctxKeyMeta, service.RequestMeta{
			IPAddress: clientIP,
			UserAgent: r.UserAgent(),
		})
		ctx = context.WithValue(ctx, ctxKeySecure, secure)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// authAndCSRFMiddleware authenticates Bearer tokens or Web Session cookies and enforces CSRF protection on cookie-authenticated mutations.
func (s *Server) authAndCSRFMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// 1. Bearer token takes precedence and is exempt from cookie CSRF checks.
		// Valid tokens are never throttled; failed Bearer verification attempts are rate-limited per IP (§7.4).
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
			raw := strings.TrimSpace(authHeader[7:])
			p, err := s.svc.AuthenticateBearer(ctx, raw)
			if err != nil {
				key := metaFromCtx(ctx).IPAddress
				if key == "" {
					key = r.RemoteAddr
				}
				if s.bearerFailLimiter != nil && !s.bearerFailLimiter.Allow(key) {
					w.Header().Set("Retry-After", "60")
					writeProblem(w, http.StatusTooManyRequests, service.CodeRateLimited, "too many failed token authentication attempts; please retry shortly")
					return
				}
				writeProblem(w, http.StatusUnauthorized, service.CodeUnauthorized, "invalid or expired bearer token")
				return
			}
			ctx = context.WithValue(ctx, ctxKeyPrincipal, &p)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// 2. Check session cookie
		var hasSessionCookie bool
		if cookie, err := r.Cookie(s.cfg.SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
			hasSessionCookie = true
			if p, err := s.svc.AuthenticateSession(ctx, cookie.Value); err == nil {
				ctx = context.WithValue(ctx, ctxKeyPrincipal, &p)
			}
		}

		// 3. Enforce CSRF protection on mutating /api/v1/* requests
		if isMutatingMethod(r.Method) && strings.HasPrefix(r.URL.Path, "/api/") {
			// Always verify Origin/Referer if present on browser requests
			if !isAllowedOrigin(r, s.cfg) {
				writeProblem(w, http.StatusForbidden, service.CodeForbidden, "cross-site request blocked by CSRF origin check")
				return
			}
			// Cookie-authenticated mutations additionally require explicit custom header (X-Flow-CSRF: 1 or X-Requested-With)
			if hasSessionCookie {
				if strings.TrimSpace(r.Header.Get("X-Flow-CSRF")) == "" && strings.TrimSpace(r.Header.Get("X-Requested-With")) == "" {
					writeProblem(w, http.StatusForbidden, service.CodeForbidden, "missing required CSRF header X-Flow-CSRF")
					return
				}
			}
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isAllowedOrigin(r *http.Request, cfg config.Config) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		ref := strings.TrimSpace(r.Header.Get("Referer"))
		if ref == "" {
			return true
		}
		u, err := url.Parse(ref)
		if err != nil || u.Host == "" {
			return false
		}
		origin = u.Scheme + "://" + u.Host
	}

	originURL, err := url.Parse(origin)
	if err != nil || originURL.Host == "" {
		return false
	}

	// Match against request Host (and X-Forwarded-Host if behind trusted proxy)
	if strings.EqualFold(originURL.Host, r.Host) {
		return true
	}
	if cfg.IsTrustedProxy(extractRemoteIP(r)) {
		if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" && strings.EqualFold(originURL.Host, xfh) {
			return true
		}
	}
	// Match against configured PublicURL
	if cfg.PublicURL != "" {
		if pub, err := url.Parse(cfg.PublicURL); err == nil && strings.EqualFold(originURL.Host, pub.Host) {
			return true
		}
	}
	// Match against explicit AllowedOrigins
	trimmedOrigin := strings.TrimRight(origin, "/")
	for _, allowed := range cfg.AllowedOrigins {
		if strings.EqualFold(trimmedOrigin, allowed) {
			return true
		}
	}
	return false
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"title":  http.StatusText(status),
		"status": status,
		"detail": detail,
		"code":   code,
	})
}

func (s *Server) buildSessionCookie(rawToken string, secure bool) http.Cookie {
	return http.Cookie{
		Name:     s.cfg.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
	}
}

func (s *Server) clearSessionCookie(secure bool) http.Cookie {
	return http.Cookie{
		Name:     s.cfg.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
}

// mcpBearerAuthMiddleware strictly requires Bearer token authentication (rejecting cookie-only or anonymous calls) on /mcp.
func (s *Server) mcpBearerAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principalFromCtx(r.Context())
		if !ok || p.AuthMethod != "bearer" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="flow-mcp"`)
			writeProblem(w, http.StatusUnauthorized, service.CodeUnauthorized, "Bearer token authentication is required for /mcp")
			return
		}
		ctx := mcp.WithPrincipal(r.Context(), *p)
		ctx = mcp.WithMeta(ctx, metaFromCtx(r.Context()))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
