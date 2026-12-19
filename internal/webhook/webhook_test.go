package webhook

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
)

func TestHMACSignVerifyAndMask(t *testing.T) {
	sec, err := GenerateSecret()
	if err != nil || !strings.HasPrefix(sec, SecretPrefix) {
		t.Fatalf("GenerateSecret failed: %q err=%v", sec, err)
	}
	masked := MaskSecret(sec)
	if masked == sec || !strings.HasPrefix(masked, SecretPrefix) || !strings.HasSuffix(masked, sec[len(sec)-4:]) {
		t.Fatalf("unexpected masked secret: %q", masked)
	}

	ts := int64(1766160000)
	body := []byte(`{"event":"task.created","task_id":"123"}`)
	sig := Sign(sec, ts, body)
	if !Verify(sec, ts, body, sig) {
		t.Fatalf("Verify failed for valid signature %s", sig)
	}
	if Verify(sec, ts+1, body, sig) {
		t.Fatalf("Verify must fail when timestamp differs")
	}
	if Verify(sec, ts, append(body, ' '), sig) {
		t.Fatalf("Verify must fail when body is tampered")
	}
	if Verify("wrong-secret", ts, body, sig) {
		t.Fatalf("Verify must fail for wrong secret")
	}
}

func TestSSRFBlockedIPsAndURLValidation(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"127.255.255.254",
		"::1",
		"10.0.0.1",
		"172.16.5.4",
		"192.168.1.10",
		"169.254.169.254",        // Cloud metadata IMDS
		"fe80::1",                // IPv6 link-local
		"fc00::1",                // IPv6 ULA
		"100.64.0.1",             // CGNAT / Tailscale
		"0.0.0.0",                // Unspecified
		"0.0.0.1",                // 0.0.0.0/8 ("this network")
		"::",                     // Unspecified v6
		"224.0.0.1",              // Multicast
		"::ffff:0.0.0.1",         // IPv4-mapped 0.0.0.0/8
		"::ffff:127.0.0.1",       // IPv4-mapped loopback
		"::ffff:169.254.169.254", // IPv4-mapped metadata!
		"::ffff:10.0.0.5",        // IPv4-mapped RFC1918
		"::127.0.0.1",            // Deprecated IPv4-compatible IPv6 (::/96)
		"2002:7f00:0001::",       // 6to4 embedded loopback (2002::/16)
		"2001::1",                // Teredo (2001::/32)
		"64:ff9b:1::1",           // NAT64 local-use (64:ff9b:1::/48)
	}
	for _, raw := range blocked {
		addr := netip.MustParseAddr(raw)
		if !IsBlockedIP(addr) {
			t.Errorf("expected IP %s to be BLOCKED", raw)
		}
	}

	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, raw := range allowed {
		addr := netip.MustParseAddr(raw)
		if IsBlockedIP(addr) {
			t.Errorf("expected public IP %s to be ALLOWED", raw)
		}
	}

	// URL validation with allowPrivate=false
	for _, bad := range []string{
		"http://example.com/hook",                // HTTP blocked by default
		"https://localhost/hook",                 // localhost blocked
		"https://localhost./hook",                // trailing-dot FQDN localhost blocked
		"https://sub.localhost./hook",            // trailing-dot .localhost blocked
		"https://foo.local./hook",                // trailing-dot .local blocked
		"https://metadata.google.internal./hook", // trailing-dot .internal blocked
		"https://.../hook",                       // empty after trailing-dot normalization
		"https://127.0.0.1/hook",                 // loopback blocked
		"https://0.0.0.1/hook",                   // 0.0.0.0/8 blocked
		"https://169.254.169.254/latest",         // metadata blocked
		"https://[::ffff:0.0.0.1]/hook",          // IPv4-mapped 0.0.0.0/8 blocked
		"https://[::ffff:127.0.0.1]/hook",        // IPv4-mapped loopback blocked
		"https://[::127.0.0.1]/hook",             // IPv4-compatible IPv6 blocked
		"https://[2002:7f00:0001::]/hook",        // 6to4 embedded loopback blocked
		"https://[2001::1]/hook",                 // Teredo blocked
		"https://user:pass@example.com/h",        // userinfo blocked
		"ftp://example.com/hook",                 // non-http scheme blocked
	} {
		if _, err := ValidateURL(bad, false); err == nil {
			t.Errorf("ValidateURL(%q, allowPrivate=false) expected error, got nil", bad)
		}
	}
	if _, err := ValidateURL("https://hooks.example.com/flow", false); err != nil {
		t.Fatalf("public HTTPS URL should be allowed: %v", err)
	}
	// With allowPrivate=true, private HTTP is permitted for self-hosted internal agents
	if _, err := ValidateURL("http://192.168.1.50:9000/hook", true); err != nil {
		t.Fatalf("private HTTP URL should be allowed when allowPrivate=true: %v", err)
	}
}

type fakeResolver struct {
	ips []net.IPAddr
}

func (r fakeResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return r.ips, nil
}

func TestDialContextDNSRebindingAndRedirectBlocking(t *testing.T) {
	// Simulate DNS returning a public IP + a private IP (dual-record rebinding attack)
	rebindingClient := NewSafeHTTPClient(false, fakeResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("93.184.216.34")},
			{IP: net.ParseIP("169.254.169.254")},
		},
	})
	req, _ := http.NewRequest(http.MethodPost, "https://rebind.attacker.example/hook", strings.NewReader("{}"))
	_, err := rebindingClient.Do(req)
	if err == nil || !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("DNS rebinding to 169.254.169.254 must fail with ErrBlockedURL, got: %v", err)
	}

	// Verify CheckRedirect strictly blocks redirects
	if err := rebindingClient.CheckRedirect(req, []*http.Request{req}); !errors.Is(err, ErrRedirectBlocked) {
		t.Fatalf("CheckRedirect must return ErrRedirectBlocked, got: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fakeOutboxStore struct {
	mu       sync.Mutex
	jobs     []DeliveryJob
	outcomes []DeliveryOutcome
}

func (s *fakeOutboxStore) ClaimDueWebhookDeliveries(_ context.Context, now time.Time, _ int) ([]DeliveryJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var due []DeliveryJob
	for _, j := range s.jobs {
		if j.Delivery.Status == model.WebhookDeliveryPending && !j.Delivery.NextRetryAt.After(now) {
			due = append(due, j)
		}
	}
	return due, nil
}

func (s *fakeOutboxStore) UpdateWebhookDeliveryOutcome(_ context.Context, out DeliveryOutcome) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcomes = append(s.outcomes, out)
	for i := range s.jobs {
		if s.jobs[i].Delivery.ID == out.DeliveryID {
			s.jobs[i].Delivery.Status = out.Status
			s.jobs[i].Delivery.AttemptCount = out.AttemptCount
			s.jobs[i].Delivery.NextRetryAt = out.NextRetryAt
			s.jobs[i].Delivery.LastHTTPStatus = out.LastHTTPStatus
			s.jobs[i].Delivery.LastError = out.LastError
			s.jobs[i].Delivery.DeliveredAt = out.DeliveredAt
		}
	}
	return nil
}

func TestWorkerDeliveryHMACAndExponentialBackoffDeadLetter(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	secret := "whsec_supersecret1234"
	delivID := uuid.New()

	st := &fakeOutboxStore{
		jobs: []DeliveryJob{{
			Delivery: model.WebhookDelivery{
				ID:          delivID,
				WebhookID:   uuid.New(),
				EventType:   "inbox.item_created",
				Payload:     []byte(`{"type":"inbox.item_created","task_id":"t1"}`),
				Status:      model.WebhookDeliveryPending,
				NextRetryAt: now,
			},
			URL:     "https://hooks.example.com/receive",
			Secret:  secret,
			Enabled: true,
		}},
	}

	w := NewWorker(st, false, nil)
	w.SetClock(func() time.Time { return now })

	// 1. Test 200 OK delivery + exact HMAC header verification
	var gotHeaders http.Header
	var gotBody []byte
	w.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotHeaders = r.Header.Clone()
			gotBody, _ = io.ReadAll(r.Body)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		}),
	})

	n, err := w.ProcessBatch(ctx)
	if err != nil || n != 1 {
		t.Fatalf("ProcessBatch expected 1, got n=%d err=%v", n, err)
	}
	if st.jobs[0].Delivery.Status != model.WebhookDeliveryDelivered || st.jobs[0].Delivery.AttemptCount != 1 {
		t.Fatalf("expected delivered after 1 attempt, got %+v", st.jobs[0].Delivery)
	}
	tsInt, _ := strconv.ParseInt(gotHeaders.Get("X-Flow-Timestamp"), 10, 64)
	if gotHeaders.Get("X-Flow-Event") != "inbox.item_created" || gotHeaders.Get("X-Flow-Delivery") != delivID.String() {
		t.Fatalf("unexpected headers: %v", gotHeaders)
	}
	if !Verify(secret, tsInt, gotBody, gotHeaders.Get("X-Flow-Signature")) {
		t.Fatalf("HMAC signature verification failed on worker outbound request!")
	}

	// 2. Test 500 failure -> exponential backoff retries -> 5th failure dead-letter 'failed'
	failID := uuid.New()
	st.jobs = []DeliveryJob{{
		Delivery: model.WebhookDelivery{
			ID:          failID,
			WebhookID:   uuid.New(),
			EventType:   "task.status_changed",
			Payload:     []byte(`{"type":"task.status_changed"}`),
			Status:      model.WebhookDeliveryPending,
			NextRetryAt: now,
		},
		URL:     "https://hooks.example.com/fail",
		Secret:  secret,
		Enabled: true,
	}}
	w.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("err"))}, nil
		}),
	})

	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		n, err := w.ProcessBatch(ctx)
		if err != nil || n != 1 {
			t.Fatalf("attempt %d: got n=%d err=%v", attempt, n, err)
		}
		d := st.jobs[0].Delivery
		if d.AttemptCount != attempt {
			t.Fatalf("attempt %d: got AttemptCount=%d", attempt, d.AttemptCount)
		}
		if attempt < MaxAttempts {
			if d.Status != model.WebhookDeliveryPending {
				t.Fatalf("attempt %d: expected pending, got %s", attempt, d.Status)
			}
			expectedDelay := NextBackoff(attempt)
			if !d.NextRetryAt.Equal(now.Add(expectedDelay)) {
				t.Fatalf("attempt %d: expected next_retry_at +%v, got %v", attempt, expectedDelay, d.NextRetryAt.Sub(now))
			}
			now = d.NextRetryAt // advance clock to trigger next retry
		} else {
			if d.Status != model.WebhookDeliveryFailed {
				t.Fatalf("attempt %d: expected dead-letter failed, got %s", attempt, d.Status)
			}
		}
	}

	// 3. Disabled webhook halts queued regular event retries immediately, while still allowing synthetic webhook.test
	called := 0
	w.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			called++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		}),
	})
	st.jobs = []DeliveryJob{
		{
			Delivery: model.WebhookDelivery{
				ID:          uuid.New(),
				WebhookID:   uuid.New(),
				EventType:   "task.created",
				Payload:     []byte(`{"event":"task.created"}`),
				Status:      model.WebhookDeliveryPending,
				NextRetryAt: now,
			},
			URL:     "https://hooks.example.com/disabled",
			Secret:  secret,
			Enabled: false,
		},
		{
			Delivery: model.WebhookDelivery{
				ID:          uuid.New(),
				WebhookID:   uuid.New(),
				EventType:   "webhook.test",
				Payload:     []byte(`{"event":"webhook.test"}`),
				Status:      model.WebhookDeliveryPending,
				NextRetryAt: now,
			},
			URL:     "https://hooks.example.com/disabled",
			Secret:  secret,
			Enabled: false,
		},
	}
	if _, err := w.ProcessBatch(ctx); err != nil {
		t.Fatalf("ProcessBatch disabled check: %v", err)
	}
	if st.jobs[0].Delivery.Status != model.WebhookDeliveryFailed || st.jobs[1].Delivery.Status != model.WebhookDeliveryDelivered || called != 1 {
		t.Fatalf("expected regular event failed & webhook.test delivered (called=1), got regular=%s test=%s called=%d",
			st.jobs[0].Delivery.Status, st.jobs[1].Delivery.Status, called)
	}
}
