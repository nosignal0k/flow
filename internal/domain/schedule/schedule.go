package schedule

import (
	"fmt"
	"sort"
	"time"

	"github.com/nosignal0k/flow/internal/domain/model"
)

// SegmentColor matches Calendar/Gantt semantic bar colors from PRD Section 6.2 & Tech Arch Section 4.4.
type SegmentColor string

const (
	SegmentColorBlue SegmentColor = "blue" // Normal active/planned interval
	SegmentColorGray SegmentColor = "gray" // Historical resumed pause interval
	SegmentColorRed  SegmentColor = "red"  // Overdue task bar (including extension to today)
)

// PauseRange represents a completed (resumed) historical pause interval [Start, End] in team civil dates.
type PauseRange struct {
	Start model.Date
	End   model.Date
}

// Segment is a contiguous, inclusive civil-date bar segment [Start, End] with a semantic color.
type Segment struct {
	Start model.Date   `json:"start"`
	End   model.Date   `json:"end"`
	Color SegmentColor `json:"color"`
}

// TimelineResult holds the computed Calendar/Gantt rendering geometry for a single task.
type TimelineResult struct {
	StartDate      model.Date `json:"start_date"`
	EndDate        model.Date `json:"end_date"`
	PlannedDueDate model.Date `json:"planned_due_date"`
	IsOverdue      bool       `json:"is_overdue"`
	OverdueDays    int        `json:"overdue_days"`
	Segments       []Segment  `json:"segments"`
}

// TodayInTimezone computes the current civil date in the given IANA timezone.
func TodayInTimezone(now time.Time, tz string) (model.Date, error) {
	if tz == "" {
		return model.Date{}, fmt.Errorf("timezone is required")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return model.Date{}, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return model.DateFromTime(now.In(loc)), nil
}

// ValidateTimezone verifies tz is a valid IANA timezone identifier.
func ValidateTimezone(tz string) error {
	if tz == "" {
		return fmt.Errorf("timezone is required")
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return nil
}

// ShouldAutoStart returns true when an unstarted task has reached its planned start date in team timezone.
func ShouldAutoStart(status model.TaskStatus, plannedStart, today model.Date) bool {
	return status == model.TaskStatusUnstarted && !today.Before(plannedStart)
}

// VisibleOnTimeline reports whether a task should appear on Calendar and Gantt views.
// PRD Section 6.2: only unstarted, in_progress, pending_review are shown (paused, completed, cancelled are hidden).
func VisibleOnTimeline(status model.TaskStatus) bool {
	switch status {
	case model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview:
		return true
	default:
		return false
	}
}

// DaysRemainingOrOverdue calculates days remaining until DDL or days overdue after DDL.
// PRD Section 3.1: a task becomes overdue ONLY after the due date has completely passed (today > plannedDue).
func DaysRemainingOrOverdue(plannedDue, today model.Date) (daysRemaining int, overdueDays int) {
	if today.After(plannedDue) {
		return 0, plannedDue.DaysUntil(today)
	}
	return today.DaysUntil(plannedDue), 0
}

// ComputeTimelineSegments computes ascending, non-overlapping inclusive date segments for Calendar & Gantt views.
// Matches Technical Architecture Section 4.4 identically:
//   - If today <= plannedDue: range is [plannedStart, plannedDue], base color blue, historical pauses overlaid in gray.
//   - If today > plannedDue: range extends to [plannedStart, today], base color red, historical pauses remain gray,
//     with PlannedDueDate preserved for drawing the original DDL marker and OverdueDays label.
func ComputeTimelineSegments(plannedStart, plannedDue, today model.Date, pauseIntervals []PauseRange) TimelineResult {
	isOverdue := today.After(plannedDue)
	endDate := plannedDue
	baseColor := SegmentColorBlue
	overdueDays := 0
	if isOverdue {
		endDate = today
		baseColor = SegmentColorRed
		overdueDays = plannedDue.DaysUntil(today)
	}

	res := TimelineResult{
		StartDate:      plannedStart,
		EndDate:        endDate,
		PlannedDueDate: plannedDue,
		IsOverdue:      isOverdue,
		OverdueDays:    overdueDays,
	}

	if endDate.Before(plannedStart) {
		return res
	}

	// Clamp and collect valid historical pause intervals intersecting [plannedStart, endDate].
	clamped := make([]PauseRange, 0, len(pauseIntervals))
	for _, p := range pauseIntervals {
		if p.Start.IsZero() || p.End.IsZero() || p.End.Before(p.Start) {
			continue
		}
		if p.End.Before(plannedStart) || p.Start.After(endDate) {
			continue
		}
		s := p.Start
		if s.Before(plannedStart) {
			s = plannedStart
		}
		e := p.End
		if e.After(endDate) {
			e = endDate
		}
		clamped = append(clamped, PauseRange{Start: s, End: e})
	}

	if len(clamped) == 0 {
		res.Segments = []Segment{{Start: plannedStart, End: endDate, Color: baseColor}}
		return res
	}

	// Sort by start date, then end date.
	sort.Slice(clamped, func(i, j int) bool {
		if !clamped[i].Start.Equal(clamped[j].Start) {
			return clamped[i].Start.Before(clamped[j].Start)
		}
		return clamped[i].End.Before(clamped[j].End)
	})

	// Coalesce overlapping or adjacent pause ranges (e.g., [10..11] and [12..13] -> [10..13]).
	merged := make([]PauseRange, 0, len(clamped))
	for _, p := range clamped {
		if len(merged) == 0 {
			merged = append(merged, p)
			continue
		}
		last := &merged[len(merged)-1]
		if !p.Start.After(last.End.AddDays(1)) {
			if p.End.After(last.End) {
				last.End = p.End
			}
		} else {
			merged = append(merged, p)
		}
	}

	// Emit alternating baseColor and gray segments covering [plannedStart, endDate].
	cursor := plannedStart
	segments := make([]Segment, 0, len(merged)*2+1)
	for _, p := range merged {
		if cursor.Before(p.Start) {
			segments = append(segments, Segment{
				Start: cursor,
				End:   p.Start.AddDays(-1),
				Color: baseColor,
			})
		}
		segments = append(segments, Segment{
			Start: p.Start,
			End:   p.End,
			Color: SegmentColorGray,
		})
		cursor = p.End.AddDays(1)
	}
	if !cursor.After(endDate) {
		segments = append(segments, Segment{
			Start: cursor,
			End:   endDate,
			Color: baseColor,
		})
	}

	res.Segments = segments
	return res
}
