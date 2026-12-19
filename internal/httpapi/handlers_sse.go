package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nosignal0k/flow/internal/service"
)

const sseHeartbeatInterval = 25 * time.Second

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromCtx(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, service.CodeUnauthorized, "authentication required")
		return
	}
	if s.sseHub == nil {
		writeProblem(w, http.StatusServiceUnavailable, service.CodeInternalError, "SSE hub unavailable")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeProblem(w, http.StatusInternalServerError, service.CodeInternalError, "streaming unsupported")
		return
	}

	// Disable per-request write deadline on long-lived SSE stream (keeping http.Server.WriteTimeout for REST)
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	var lastEventID uint64
	rawLast := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if rawLast == "" {
		rawLast = strings.TrimSpace(r.URL.Query().Get("last_event_id"))
	}
	if rawLast != "" {
		if parsed, err := strconv.ParseUint(rawLast, 10, 64); err == nil {
			lastEventID = parsed
		}
	}

	ch, replay, needResync, unsub := s.sseHub.Subscribe(p.Account.ID, lastEventID)
	defer unsub()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	_, _ = fmt.Fprint(w, "retry: 3000\n\n")
	if needResync {
		_, _ = fmt.Fprint(w, "event: resync_required\ndata: {\"type\":\"resync_required\"}\n\n")
	} else {
		for _, ev := range replay {
			_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, ev.Data)
		}
	}
	flusher.Flush()

	ticker := time.NewTicker(sseHeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, ev.Data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
