package sse

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const (
	defaultMaxBufferPerUser = 256
	defaultBufferTTL        = 5 * time.Minute
	clientChannelSize       = 64
)

// Event represents a single server-sent event delivered to an authorized account.
type Event struct {
	ID        uint64
	Type      string
	Data      []byte
	Timestamp time.Time
}

type clientSub struct {
	ch chan Event
}

type userState struct {
	subs   map[*clientSub]struct{}
	buffer []Event // bounded ring of recent events for Last-Event-ID replay
}

// Hub manages per-account multi-connection SSE streams and bounded Last-Event-ID replay buffers.
type Hub struct {
	nextID    atomic.Uint64
	maxBuffer int
	bufferTTL time.Duration
	nowFn     func() time.Time

	mu     sync.Mutex
	closed bool
	users  map[uuid.UUID]*userState
}

// NewHub constructs an SSE Hub with a 5-minute / 256-event per-user replay buffer.
func NewHub() *Hub {
	return &Hub{
		maxBuffer: defaultMaxBufferPerUser,
		bufferTTL: defaultBufferTTL,
		nowFn:     func() time.Time { return time.Now().UTC() },
		users:     make(map[uuid.UUID]*userState),
	}
}

// SetBufferLimits overrides ring buffer size and TTL (useful in unit tests).
func (h *Hub) SetBufferLimits(maxEvents int, ttl time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if maxEvents > 0 {
		h.maxBuffer = maxEvents
	}
	if ttl > 0 {
		h.bufferTTL = ttl
	}
}

// Publish fans out an event strictly to the specified authorized account IDs.
func (h *Hub) Publish(accountIDs []uuid.UUID, eventType string, payload map[string]any) {
	if len(accountIDs) == 0 {
		return
	}
	body := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		body[k] = v
	}
	body["type"] = eventType
	raw, err := json.Marshal(body)
	if err != nil {
		return
	}

	ev := Event{
		ID:        h.nextID.Add(1),
		Type:      eventType,
		Data:      raw,
		Timestamp: h.nowFn(),
	}

	seen := make(map[uuid.UUID]struct{}, len(accountIDs))

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}

	cutoff := ev.Timestamp.Add(-h.bufferTTL)
	for _, uid := range accountIDs {
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}

		st := h.getOrCreateUserLocked(uid)
		st.buffer = pruneBuffer(st.buffer, cutoff, h.maxBuffer-1)
		st.buffer = append(st.buffer, ev)

		for sub := range st.subs {
			select {
			case sub.ch <- ev:
			default:
				// Slow consumer: drain oldest and emit resync_required so client refetches cleanly
				select {
				case <-sub.ch:
				default:
				}
				resyncData, _ := json.Marshal(map[string]any{"type": "resync_required"})
				select {
				case sub.ch <- Event{ID: ev.ID, Type: "resync_required", Data: resyncData, Timestamp: ev.Timestamp}:
				default:
				}
			}
		}
	}
}

// Subscribe registers a new SSE connection for accountID.
// If lastEventID > 0, it replays missed events from the per-user buffer or signals needResync=true
// when lastEventID predates the oldest retained event (or is ahead of the server sequence).
func (h *Hub) Subscribe(accountID uuid.UUID, lastEventID uint64) (ch <-chan Event, replay []Event, needResync bool, unsubscribe func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	sub := &clientSub{ch: make(chan Event, clientChannelSize)}
	if h.closed {
		close(sub.ch)
		return sub.ch, nil, false, func() {}
	}

	st := h.getOrCreateUserLocked(accountID)
	now := h.nowFn()
	cutoff := now.Add(-h.bufferTTL)
	st.buffer = pruneBuffer(st.buffer, cutoff, h.maxBuffer)

	if lastEventID > 0 {
		currentHead := h.nextID.Load()
		if lastEventID > currentHead {
			// Server restarted or ID is from an older process -> client must resync
			needResync = true
		} else if len(st.buffer) == 0 {
			if currentHead > lastEventID {
				needResync = true
			}
		} else {
			// Check if lastEventID is older than what our buffer can cover safely
			foundIdx := -1
			for i, ev := range st.buffer {
				if ev.ID == lastEventID {
					foundIdx = i
					break
				}
			}
			if foundIdx >= 0 {
				if foundIdx+1 < len(st.buffer) {
					replay = make([]Event, len(st.buffer)-(foundIdx+1))
					copy(replay, st.buffer[foundIdx+1:])
				}
			} else if st.buffer[0].ID > lastEventID {
				// Gap: buffer evicted events since lastEventID
				needResync = true
			} else {
				// lastEventID falls between two user events (other users' events had intermediate global IDs)
				for _, ev := range st.buffer {
					if ev.ID > lastEventID {
						replay = append(replay, ev)
					}
				}
			}
		}
	}

	st.subs[sub] = struct{}{}

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if u, ok := h.users[accountID]; ok {
				if _, exists := u.subs[sub]; exists {
					delete(u.subs, sub)
					close(sub.ch)
				}
				if len(u.subs) == 0 && len(u.buffer) == 0 {
					delete(h.users, accountID)
				}
			}
		})
	}
	return sub.ch, replay, needResync, unsub
}

// Close closes all active subscriber channels for clean graceful server shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for uid, st := range h.users {
		for sub := range st.subs {
			close(sub.ch)
			delete(st.subs, sub)
		}
		delete(h.users, uid)
	}
}

func (h *Hub) getOrCreateUserLocked(uid uuid.UUID) *userState {
	st, ok := h.users[uid]
	if !ok {
		st = &userState{subs: make(map[*clientSub]struct{})}
		h.users[uid] = st
	}
	return st
}

func pruneBuffer(buf []Event, cutoff time.Time, maxKeep int) []Event {
	start := 0
	for start < len(buf) && buf[start].Timestamp.Before(cutoff) {
		start++
	}
	if start > 0 {
		buf = buf[start:]
	}
	if maxKeep >= 0 && len(buf) > maxKeep {
		buf = buf[len(buf)-maxKeep:]
	}
	return buf
}
