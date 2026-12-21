package entity

import (
	"errors"
	"strings"
	"time"
)

type Window string

const (
	WindowToday Window = "today"
	Window7D    Window = "7d"
	Window30D   Window = "30d"
)

type CoverageStatus string

const (
	CoverageNoSamples   CoverageStatus = "no_samples"
	CoverageUncollected CoverageStatus = "uncollected"
	CoveragePartial     CoverageStatus = "partial"
	CoverageComplete    CoverageStatus = "complete"
)

var ErrInvalidWindow = errors.New("invalid admin ops window")

func ParseWindow(raw string) (Window, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Window7D, nil
	}
	switch Window(trimmed) {
	case WindowToday, Window7D, Window30D:
		return Window(trimmed), nil
	default:
		return "", ErrInvalidWindow
	}
}

func (w Window) Days() int {
	switch w {
	case WindowToday:
		return 1
	case Window7D:
		return 7
	case Window30D:
		return 30
	default:
		return 0
	}
}

type AssistantStats struct {
	TotalAnswers     int64
	TrackedAnswers   int64
	UntrackedAnswers int64
	DegradedAnswers  int64
	DegradedRate     *float64
	Coverage         CoverageStatus
}

func BuildAssistantStats(total, tracked, degraded int64) AssistantStats {
	if total < 0 {
		total = 0
	}
	if tracked < 0 {
		tracked = 0
	}
	if tracked > total {
		tracked = total
	}
	if degraded < 0 {
		degraded = 0
	}
	if degraded > tracked {
		degraded = tracked
	}
	untracked := total - tracked
	stats := AssistantStats{
		TotalAnswers:     total,
		TrackedAnswers:   tracked,
		UntrackedAnswers: untracked,
		DegradedAnswers:  degraded,
	}
	switch {
	case total == 0:
		stats.Coverage = CoverageNoSamples
	case tracked == 0:
		stats.Coverage = CoverageUncollected
	case untracked > 0:
		stats.Coverage = CoveragePartial
		rate := float64(degraded) / float64(tracked)
		stats.DegradedRate = &rate
	default:
		stats.Coverage = CoverageComplete
		rate := float64(degraded) / float64(tracked)
		stats.DegradedRate = &rate
	}
	return stats
}

func (a AssistantStats) clone() AssistantStats {
	cp := a
	if a.DegradedRate != nil {
		v := *a.DegradedRate
		cp.DegradedRate = &v
	}
	return cp
}

type Summary struct {
	NewUsers          int64
	PostsCreated      int64
	UniquePostAuthors int64
	CommentsCreated   int64
	Assistant         AssistantStats
}

type CommunityStock struct {
	PublishedPosts    int64
	PublishedComments int64
}

type DailyPoint struct {
	Date              string
	NewUsers          int64
	PostsCreated      int64
	UniquePostAuthors int64
	CommentsCreated   int64
	Assistant         AssistantStats
}

type Overview struct {
	Window      Window
	Timezone    string
	RangeStart  string
	RangeEnd    string
	GeneratedAt time.Time
	Summary     Summary
	Stock       CommunityStock
	Days        []DailyPoint
}

func (o Overview) Clone() Overview {
	cp := o
	cp.Summary.Assistant = o.Summary.Assistant.clone()
	if o.Days != nil {
		cp.Days = make([]DailyPoint, len(o.Days))
		for i, d := range o.Days {
			d.Assistant = d.Assistant.clone()
			cp.Days[i] = d
		}
	}
	return cp
}
