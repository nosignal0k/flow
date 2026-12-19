package schedule

import (
	"reflect"
	"testing"
	"time"

	"github.com/nosignal0k/flow/internal/domain/model"
)

func TestTodayInTimezoneAndAutoStart(t *testing.T) {
	// 2026-12-19 16:30:00 UTC is 2026-12-20 00:30:00 in Asia/Shanghai, and 2026-12-19 11:30:00 in America/New_York
	utcNow := time.Date(2026, 12, 19, 16, 30, 0, 0, time.UTC)

	shDate, err := TodayInTimezone(utcNow, "Asia/Shanghai")
	if err != nil {
		t.Fatalf("Asia/Shanghai failed: %v", err)
	}
	if shDate.String() != "2026-12-20" {
		t.Fatalf("expected 2026-12-20 in Shanghai, got %s", shDate)
	}

	nyDate, err := TodayInTimezone(utcNow, "America/New_York")
	if err != nil {
		t.Fatalf("America/New_York failed: %v", err)
	}
	if nyDate.String() != "2026-12-19" {
		t.Fatalf("expected 2026-12-19 in New York, got %s", nyDate)
	}

	planned := model.MustParseDate("2026-12-20")
	if !ShouldAutoStart(model.TaskStatusUnstarted, planned, shDate) {
		t.Fatalf("should auto-start in Shanghai on 2026-12-20")
	}
	if ShouldAutoStart(model.TaskStatusUnstarted, planned, nyDate) {
		t.Fatalf("should NOT auto-start in New York on 2026-12-19")
	}
	if ShouldAutoStart(model.TaskStatusPaused, planned, shDate) {
		t.Fatalf("paused task must NOT auto-start")
	}

	if _, err := TodayInTimezone(utcNow, "Mars/Olympus"); err == nil {
		t.Fatalf("expected error for invalid timezone")
	}
}

func TestDaysRemainingOrOverdueAndVisibility(t *testing.T) {
	due := model.MustParseDate("2026-12-20")

	rem, over := DaysRemainingOrOverdue(due, model.MustParseDate("2026-12-18"))
	if rem != 2 || over != 0 {
		t.Fatalf("before due: got rem=%d over=%d", rem, over)
	}
	// Due date itself is NOT overdue (overdue only after due date passes)
	rem, over = DaysRemainingOrOverdue(due, model.MustParseDate("2026-12-20"))
	if rem != 0 || over != 0 {
		t.Fatalf("on due date: got rem=%d over=%d", rem, over)
	}
	// Day after due date is 1 day overdue
	rem, over = DaysRemainingOrOverdue(due, model.MustParseDate("2026-12-21"))
	if rem != 0 || over != 1 {
		t.Fatalf("day after due: got rem=%d over=%d", rem, over)
	}

	if !VisibleOnTimeline(model.TaskStatusUnstarted) || !VisibleOnTimeline(model.TaskStatusInProgress) || !VisibleOnTimeline(model.TaskStatusPendingReview) {
		t.Fatalf("active statuses must be visible on timeline")
	}
	if VisibleOnTimeline(model.TaskStatusPaused) || VisibleOnTimeline(model.TaskStatusCompleted) || VisibleOnTimeline(model.TaskStatusCancelled) {
		t.Fatalf("paused/completed/cancelled must be hidden from timeline")
	}
}

func TestComputeTimelineSegments(t *testing.T) {
	d := model.MustParseDate

	tests := []struct {
		name           string
		start          model.Date
		due            model.Date
		today          model.Date
		pauses         []PauseRange
		wantEnd        model.Date
		wantOverdue    bool
		wantOverdueDay int
		wantSegments   []Segment
	}{
		{
			name:        "normal task without pauses",
			start:       d("2026-12-10"),
			due:         d("2026-12-15"),
			today:       d("2026-12-12"),
			wantEnd:     d("2026-12-15"),
			wantOverdue: false,
			wantSegments: []Segment{
				{Start: d("2026-12-10"), End: d("2026-12-15"), Color: SegmentColorBlue},
			},
		},
		{
			name:  "normal task with single-day pause in middle",
			start: d("2026-12-08"),
			due:   d("2026-12-12"),
			today: d("2026-12-11"),
			pauses: []PauseRange{
				{Start: d("2026-12-10"), End: d("2026-12-10")},
			},
			wantEnd:     d("2026-12-12"),
			wantOverdue: false,
			wantSegments: []Segment{
				{Start: d("2026-12-08"), End: d("2026-12-09"), Color: SegmentColorBlue},
				{Start: d("2026-12-10"), End: d("2026-12-10"), Color: SegmentColorGray},
				{Start: d("2026-12-11"), End: d("2026-12-12"), Color: SegmentColorBlue},
			},
		},
		{
			name:  "overdue task extends to today in red while preserving historical gray pause",
			start: d("2026-12-01"),
			due:   d("2026-12-05"),
			today: d("2026-12-08"),
			pauses: []PauseRange{
				{Start: d("2026-12-03"), End: d("2026-12-04")},
			},
			wantEnd:        d("2026-12-08"),
			wantOverdue:    true,
			wantOverdueDay: 3,
			wantSegments: []Segment{
				{Start: d("2026-12-01"), End: d("2026-12-02"), Color: SegmentColorRed},
				{Start: d("2026-12-03"), End: d("2026-12-04"), Color: SegmentColorGray},
				{Start: d("2026-12-05"), End: d("2026-12-08"), Color: SegmentColorRed},
			},
		},
		{
			name:  "adjacent and overlapping pauses coalesce and out-of-range pauses clamp or ignore",
			start: d("2026-12-10"),
			due:   d("2026-12-20"),
			today: d("2026-12-15"),
			pauses: []PauseRange{
				{Start: d("2026-12-01"), End: d("2026-12-05")}, // completely before planned start -> ignored
				{Start: d("2026-12-12"), End: d("2026-12-13")},
				{Start: d("2026-12-14"), End: d("2026-12-15")}, // adjacent -> merges with 12..13
				{Start: d("2026-12-18"), End: d("2026-12-25")}, // clamped to 20
			},
			wantEnd:     d("2026-12-20"),
			wantOverdue: false,
			wantSegments: []Segment{
				{Start: d("2026-12-10"), End: d("2026-12-11"), Color: SegmentColorBlue},
				{Start: d("2026-12-12"), End: d("2026-12-15"), Color: SegmentColorGray},
				{Start: d("2026-12-16"), End: d("2026-12-17"), Color: SegmentColorBlue},
				{Start: d("2026-12-18"), End: d("2026-12-20"), Color: SegmentColorGray},
			},
		},
		{
			name:  "pause covering entire planned range yields single gray segment",
			start: d("2026-12-10"),
			due:   d("2026-12-12"),
			today: d("2026-12-12"),
			pauses: []PauseRange{
				{Start: d("2026-12-09"), End: d("2026-12-13")},
			},
			wantEnd:     d("2026-12-12"),
			wantOverdue: false,
			wantSegments: []Segment{
				{Start: d("2026-12-10"), End: d("2026-12-12"), Color: SegmentColorGray},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeTimelineSegments(tc.start, tc.due, tc.today, tc.pauses)
			if !got.EndDate.Equal(tc.wantEnd) || got.IsOverdue != tc.wantOverdue || got.OverdueDays != tc.wantOverdueDay {
				t.Fatalf("unexpected header: got end=%s overdue=%v days=%d", got.EndDate, got.IsOverdue, got.OverdueDays)
			}
			if !reflect.DeepEqual(got.Segments, tc.wantSegments) {
				t.Fatalf("segments mismatch:\ngot:  %+v\nwant: %+v", got.Segments, tc.wantSegments)
			}
		})
	}
}
