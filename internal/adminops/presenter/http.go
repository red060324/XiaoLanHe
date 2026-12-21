package presenter

import (
	"time"

	"github.com/red060324/XiaoLanHe/internal/adminops/entity"
)

type AssistantStatsResponse struct {
	TotalAnswers     int64                 `json:"totalAnswers"`
	TrackedAnswers   int64                 `json:"trackedAnswers"`
	UntrackedAnswers int64                 `json:"untrackedAnswers"`
	DegradedAnswers  int64                 `json:"degradedAnswers"`
	DegradedRate     *float64              `json:"degradedRate"`
	Coverage         entity.CoverageStatus `json:"coverage"`
}

type SummaryResponse struct {
	NewUsers          int64                  `json:"newUsers"`
	PostsCreated      int64                  `json:"postsCreated"`
	UniquePostAuthors int64                  `json:"uniquePostAuthors"`
	CommentsCreated   int64                  `json:"commentsCreated"`
	Assistant         AssistantStatsResponse `json:"assistant"`
}

type StockResponse struct {
	PublishedPosts    int64 `json:"publishedPosts"`
	PublishedComments int64 `json:"publishedComments"`
}

type DailyPointResponse struct {
	Date              string                 `json:"date"`
	NewUsers          int64                  `json:"newUsers"`
	PostsCreated      int64                  `json:"postsCreated"`
	UniquePostAuthors int64                  `json:"uniquePostAuthors"`
	CommentsCreated   int64                  `json:"commentsCreated"`
	Assistant         AssistantStatsResponse `json:"assistant"`
}

type OverviewResponse struct {
	Window      entity.Window        `json:"window"`
	Timezone    string               `json:"timezone"`
	RangeStart  string               `json:"rangeStart"`
	RangeEnd    string               `json:"rangeEnd"`
	GeneratedAt string               `json:"generatedAt"`
	Summary     SummaryResponse      `json:"summary"`
	Stock       StockResponse        `json:"stock"`
	Days        []DailyPointResponse `json:"days"`
}

func PresentOverview(in entity.Overview) OverviewResponse {
	days := make([]DailyPointResponse, len(in.Days))
	for i, d := range in.Days {
		days[i] = DailyPointResponse{
			Date:              d.Date,
			NewUsers:          d.NewUsers,
			PostsCreated:      d.PostsCreated,
			UniquePostAuthors: d.UniquePostAuthors,
			CommentsCreated:   d.CommentsCreated,
			Assistant:         presentAssistant(d.Assistant),
		}
	}
	return OverviewResponse{
		Window:      in.Window,
		Timezone:    in.Timezone,
		RangeStart:  in.RangeStart,
		RangeEnd:    in.RangeEnd,
		GeneratedAt: in.GeneratedAt.Format(time.RFC3339),
		Summary: SummaryResponse{
			NewUsers:          in.Summary.NewUsers,
			PostsCreated:      in.Summary.PostsCreated,
			UniquePostAuthors: in.Summary.UniquePostAuthors,
			CommentsCreated:   in.Summary.CommentsCreated,
			Assistant:         presentAssistant(in.Summary.Assistant),
		},
		Stock: StockResponse{
			PublishedPosts:    in.Stock.PublishedPosts,
			PublishedComments: in.Stock.PublishedComments,
		},
		Days: days,
	}
}

func presentAssistant(in entity.AssistantStats) AssistantStatsResponse {
	var rate *float64
	if in.DegradedRate != nil {
		v := *in.DegradedRate
		rate = &v
	}
	return AssistantStatsResponse{
		TotalAnswers:     in.TotalAnswers,
		TrackedAnswers:   in.TrackedAnswers,
		UntrackedAnswers: in.UntrackedAnswers,
		DegradedAnswers:  in.DegradedAnswers,
		DegradedRate:     rate,
		Coverage:         in.Coverage,
	}
}
