package usecase

import (
	"context"
	"time"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

const (
	DocStatusPending    = "PENDING"
	DocStatusProcessing = "PROCESSING"
	DocStatusProcessed  = "PROCESSED"
	DocStatusFailed     = "FAILED"
)

// TruthDocument is the PostgreSQL system-of-record row for a managed knowledge document.
type TruthDocument struct {
	ID            string
	SourceKey     string
	GameCode      string
	GroupID       string
	SourceType    string
	Title         string
	SourceURL     string
	RegionCode    string
	PatchVersion  string
	ContentSHA256 string
	ContentText   string
	ContentLength int
	ChunksCount   int
	Status        string
	TrackID       string
	FailureCode   string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TruthEpisode is one semantic Markdown chapter belonging to a TruthDocument.
type TruthEpisode struct {
	ID           int64
	DocumentID   string
	SeqIndex     int
	HeadingPath  string
	Content      string
	SearchTokens []string
	EpisodeUUID  string
	Status       string
	ErrorMessage string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// TruthEpisodeCandidate is returned by PG exact-term chapter search.
type TruthEpisodeCandidate struct {
	DocumentID   string
	EpisodeID    int64
	EpisodeUUID  string
	SourceKey    string
	GameCode     string
	GroupID      string
	Title        string
	PatchVersion string
	HeadingPath  string
	Content      string
	Score        float64
}

// TruthEpisodeSource maps a Graphiti episode_uuid back to its managed document metadata.
type TruthEpisodeSource struct {
	EpisodeUUID  string
	DocumentID   string
	SourceKey    string
	GameCode     string
	PatchVersion string
	Title        string
}

// TruthStore is the narrow PostgreSQL boundary owned by the knowledge module
// for Graphiti document truth, resumable chapter tracking, and exact-term PG search.
type TruthStore interface {
	CreateOrGetDocument(ctx context.Context, doc TruthDocument, episodes []TruthEpisode) (stored TruthDocument, replayed bool, needsIngest bool, err error)
	GetDocumentByID(ctx context.Context, id string) (TruthDocument, error)
	GetDocumentBySourceKey(ctx context.Context, sourceKey string) (TruthDocument, error)
	ListDocuments(ctx context.Context, in entity.ListInput) (entity.DocumentList, error)
	GetTrack(ctx context.Context, trackID string) (entity.Track, error)
	ListDocumentEpisodes(ctx context.Context, documentID string) ([]TruthEpisode, error)
	MarkDocumentProcessing(ctx context.Context, documentID string) error
	UpdateEpisodeResult(ctx context.Context, episodeID int64, status, episodeUUID, errMsg string) error
	FinalizeDocumentStatus(ctx context.Context, documentID, status, failureCode string) error
	RecoverStaleProcessing(ctx context.Context) (int64, error)
	DeleteDocument(ctx context.Context, documentID string) error
	SearchEpisodesByTokens(ctx context.Context, gameCode string, tokens []string, rawTerms []string, limit int) ([]TruthEpisodeCandidate, error)
	ResolveEpisodeSources(ctx context.Context, episodeUUIDs []string) (map[string]TruthEpisodeSource, error)
	ListActiveGroupIDs(ctx context.Context) ([]string, error)
	CountDocumentsByStatus(ctx context.Context) (map[string]int, error)
}

// KnowledgeVersionProvider is an optional narrow interface implemented by
// PostgreSQL TruthStore to expose a lightweight PROCESSED-document fingerprint
// for cross-process cache invalidation without requiring Redis access from CLIs.
type KnowledgeVersionProvider interface {
	KnowledgeVersion(ctx context.Context) (string, error)
}
