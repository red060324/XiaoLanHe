package usecase

import "context"

type Route string

const (
	RouteDirect   Route = "DIRECT_CHAT"
	RouteClarify  Route = "CLARIFY"
	RouteEvidence Route = "EVIDENCE_ANSWER"
)

type Evidence struct {
	ID                          string
	Source, Title, Content, URL string
	PublishedAt                 string
	Score                       float64
}

// AssistantProfile is a typed, explicit preference projection. It is kept
// separate from conversation text so routing and query planning do not receive
// profile data implicitly.
type AssistantProfile struct {
	FavoriteGenres     []string `json:"favoriteGenres,omitempty"`
	PreferredPlatforms []string `json:"preferredPlatforms,omitempty"`
	DefaultRegion      string   `json:"defaultRegion,omitempty"`
	PreferredLanguages []string `json:"preferredLanguages,omitempty"`
	MaxPriceMinor      *int64   `json:"maxPriceMinor,omitempty"`
	Currency           string   `json:"currency,omitempty"`
}

type AnswerRequest struct {
	Message, Context, ResponseMode string
	Route                          Route
	Evidence                       []Evidence
	Notes                          []string
	Plan                           string
	Profile                        AssistantProfile
}

type AnswerNode interface {
	GenerateAnswer(context.Context, AnswerRequest) (Answer, error)
	StreamAnswer(context.Context, AnswerRequest) (AnswerStream, error)
}
