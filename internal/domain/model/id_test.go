package model

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewIDIsUUIDv7AndMonotonic(t *testing.T) {
	prev := NewID()
	if prev.Version() != uuid.Version(7) {
		t.Fatalf("expected UUID version 7, got %d", prev.Version())
	}
	for i := 0; i < 100; i++ {
		next := NewID()
		if next.Version() != uuid.Version(7) {
			t.Fatalf("expected UUID version 7, got %d", next.Version())
		}
		if next == prev {
			t.Fatalf("duplicate UUID generated: %s", next)
		}
		if next.String() < prev.String() {
			t.Fatalf("UUIDv7 not monotonic: %s < %s", next, prev)
		}
		prev = next
	}
}

func TestDateOperations(t *testing.T) {
	d1, err := ParseDate("2026-12-19")
	if err != nil {
		t.Fatalf("ParseDate failed: %v", err)
	}
	if d1.String() != "2026-12-19" {
		t.Fatalf("expected 2026-12-19, got %s", d1.String())
	}
	d2 := d1.AddDays(5)
	if d2.String() != "2026-12-24" {
		t.Fatalf("expected 2026-12-24, got %s", d2.String())
	}
	if got := d1.DaysUntil(d2); got != 5 {
		t.Fatalf("expected 5 days, got %d", got)
	}
	if got := d2.DaysUntil(d1); got != -5 {
		t.Fatalf("expected -5 days, got %d", got)
	}
	if !d1.Before(d2) || !d2.After(d1) || d1.Equal(d2) {
		t.Fatalf("unexpected date ordering between %s and %s", d1, d2)
	}

	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	tm := time.Date(2026, 12, 19, 23, 30, 0, 0, loc)
	if got := DateFromTime(tm); !got.Equal(d1) {
		t.Fatalf("DateFromTime expected %s, got %s", d1, got)
	}
}
