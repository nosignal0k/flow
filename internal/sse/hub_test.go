package sse

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHubPublishIsolationReplayAndResync(t *testing.T) {
	hub := NewHub()
	hub.SetBufferLimits(3, time.Minute)
	defer hub.Close()

	alice := uuid.New()
	bob := uuid.New()

	// Subscribe Alice and Bob (multi-connection for Alice)
	chA1, _, _, unsubA1 := hub.Subscribe(alice, 0)
	defer unsubA1()
	chA2, _, _, unsubA2 := hub.Subscribe(alice, 0)
	defer unsubA2()
	chB, _, _, unsubB := hub.Subscribe(bob, 0)
	defer unsubB()

	// Publish strictly to Alice -> both Alice connections get it; Bob gets NOTHING
	hub.Publish([]uuid.UUID{alice, alice}, "task.updated", map[string]any{"task_id": "t1"})

	var firstID uint64
	select {
	case ev := <-chA1:
		firstID = ev.ID
		if ev.Type != "task.updated" {
			t.Fatalf("unexpected type %s", ev.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Alice conn 1")
	}
	select {
	case ev := <-chA2:
		if ev.ID != firstID {
			t.Fatalf("conn 2 id mismatch: %d != %d", ev.ID, firstID)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Alice conn 2")
	}
	select {
	case ev := <-chB:
		t.Fatalf("Bob must NOT receive Alice-only event: %+v", ev)
	case <-time.After(30 * time.Millisecond):
	}

	// Publish 2 more events to Alice -> reconnect with Last-Event-ID = firstID replays both!
	hub.Publish([]uuid.UUID{alice}, "inbox.changed", map[string]any{"task_id": "t1"})
	hub.Publish([]uuid.UUID{alice}, "session.message_created", map[string]any{"task_id": "t1", "seq": 2})

	_, replay, needResync, unsubReplay := hub.Subscribe(alice, firstID)
	defer unsubReplay()
	if needResync || len(replay) != 2 || replay[0].Type != "inbox.changed" || replay[1].Type != "session.message_created" {
		t.Fatalf("unexpected replay: needResync=%v replay=%+v", needResync, replay)
	}

	// Evict firstID from buffer (limit=3) -> reconnect with firstID must trigger needResync=true!
	hub.Publish([]uuid.UUID{alice}, "task.updated", map[string]any{"task_id": "t2"})
	_, _, needResyncGap, unsubGap := hub.Subscribe(alice, firstID)
	defer unsubGap()
	if !needResyncGap {
		t.Fatalf("expected needResync=true when Last-Event-ID was evicted from buffer")
	}

	// Close terminates subscriber channels cleanly
	hub.Close()
	if _, open := <-chB; open {
		t.Fatalf("expected subscriber channel closed after Hub.Close()")
	}
}
