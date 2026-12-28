package presenter

import (
	"strconv"
	"time"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

type DocumentRequest struct {
	SourceType   string `json:"sourceType"`
	Title        string `json:"title"`
	SourceURL    string `json:"sourceUrl"`
	GameCode     string `json:"gameCode"`
	RegionCode   string `json:"regionCode"`
	PatchVersion string `json:"patchVersion"`
	ContentText  string `json:"contentText"`
}

func (r DocumentRequest) Draft() entity.DocumentDraft {
	return entity.DocumentDraft{SourceType: r.SourceType, Title: r.Title, SourceURL: r.SourceURL, GameCode: r.GameCode, RegionCode: r.RegionCode, PatchVersion: r.PatchVersion, ContentText: r.ContentText}
}

type AcceptedResponse struct {
	TrackID   string `json:"trackId"`
	SourceKey string `json:"sourceKey"`
	Status    string `json:"status"`
	Replayed  bool   `json:"replayed,omitempty"`
}
type EvidenceResponse struct {
	EvidenceID  string            `json:"evidenceId"`
	Kind        string            `json:"kind"`
	Text        string            `json:"text"`
	SourceKey   string            `json:"sourceKey"`
	ReferenceID string            `json:"referenceId,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}
type SearchResponse struct {
	Query    string             `json:"query"`
	Provider string             `json:"provider"`
	Mode     string             `json:"mode"`
	Items    []EvidenceResponse `json:"items"`
}
type FetchURLRequest struct {
	URL string `json:"url"`
}

type FetchedPageResponse struct {
	URL               string `json:"url"`
	Title             string `json:"title"`
	ContentText       string `json:"contentText"`
	SourceType        string `json:"sourceType"`
	Extractor         string `json:"extractor"`
	SuggestedGameCode string `json:"suggestedGameCode,omitempty"`
	Truncated         bool   `json:"truncated,omitempty"`
}

type DocumentResponse struct {
	DocumentID    string  `json:"documentId"`
	SourceKey     string  `json:"sourceKey"`
	Title         string  `json:"title,omitempty"`
	GameCode      string  `json:"gameCode,omitempty"`
	Status        string  `json:"status"`
	ContentLength int     `json:"contentLength"`
	ChunksCount   int     `json:"chunksCount"`
	CreatedAt     string  `json:"createdAt,omitempty"`
	UpdatedAt     string  `json:"updatedAt,omitempty"`
	FailureCode   *string `json:"failureCode"`
}
type TrackResponse struct {
	TrackID      string             `json:"trackId"`
	Documents    []DocumentResponse `json:"documents"`
	TotalCount   int                `json:"totalCount"`
	StatusCounts map[string]int     `json:"statusCounts"`
}
type ListResponse struct {
	Items      []DocumentResponse `json:"items"`
	Page       int                `json:"page"`
	PageSize   int                `json:"pageSize"`
	TotalCount int                `json:"totalCount"`
	TotalPages int                `json:"totalPages"`
}
type GraphLabelsResponse struct {
	Items      []string `json:"items"`
	TotalCount int      `json:"totalCount"`
}
type GraphNodeResponse struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	EntityType   string   `json:"entityType"`
	Descriptions []string `json:"descriptions"`
}
type GraphEdgeResponse struct {
	ID          string  `json:"id"`
	Source      string  `json:"source"`
	Target      string  `json:"target"`
	Keywords    string  `json:"keywords"`
	Description string  `json:"description"`
	Weight      float64 `json:"weight"`
	ValidAt     string  `json:"validAt,omitempty"`
	InvalidAt   string  `json:"invalidAt,omitempty"`
}
type GraphResponse struct {
	Label       string              `json:"label"`
	Nodes       []GraphNodeResponse `json:"nodes"`
	Edges       []GraphEdgeResponse `json:"edges"`
	IsTruncated bool                `json:"isTruncated"`
}

func PresentAccepted(value entity.AcceptedDocument) AcceptedResponse {
	return AcceptedResponse{TrackID: value.TrackID, SourceKey: value.SourceKey, Status: value.Status, Replayed: value.Replayed}
}
func PresentSearch(value entity.SearchResult) SearchResponse {
	items := make([]EvidenceResponse, len(value.Items))
	for i, item := range value.Items {
		items[i] = EvidenceResponse{EvidenceID: item.EvidenceID, Kind: item.Kind, Text: item.Text, SourceKey: item.SourceKey, ReferenceID: item.ReferenceID, Attributes: item.Attributes}
	}
	return SearchResponse{Query: value.Query, Provider: value.Provider, Mode: string(value.Mode), Items: items}
}
func PresentTrack(value entity.Track) TrackResponse {
	return TrackResponse{TrackID: value.TrackID, Documents: presentDocuments(value.Documents), TotalCount: value.TotalCount, StatusCounts: value.StatusCounts}
}
func PresentList(value entity.DocumentList) ListResponse {
	return ListResponse{Items: presentDocuments(value.Items), Page: value.Page, PageSize: value.PageSize, TotalCount: value.TotalCount, TotalPages: value.TotalPages}
}
func PresentGraphLabels(items []string, total int) GraphLabelsResponse {
	if items == nil {
		items = []string{}
	}
	return GraphLabelsResponse{Items: items, TotalCount: total}
}
func PresentGraph(value entity.GraphSnapshot) GraphResponse {
	nodes := make([]GraphNodeResponse, len(value.Nodes))
	for i, n := range value.Nodes {
		descs := n.Descriptions
		if descs == nil {
			descs = []string{}
		}
		nodes[i] = GraphNodeResponse{
			ID:           n.ID,
			Label:        n.Label,
			EntityType:   n.EntityType,
			Descriptions: descs,
		}
	}
	edges := make([]GraphEdgeResponse, len(value.Edges))
	for i, e := range value.Edges {
		edges[i] = GraphEdgeResponse{
			ID:          e.ID,
			Source:      e.Source,
			Target:      e.Target,
			Keywords:    e.Keywords,
			Description: e.Description,
			Weight:      e.Weight,
			ValidAt:     e.ValidAt,
			InvalidAt:   e.InvalidAt,
		}
	}
	return GraphResponse{
		Label:       value.Label,
		Nodes:       nodes,
		Edges:       edges,
		IsTruncated: value.IsTruncated,
	}
}
func PresentFetchedPage(value entity.FetchedPage) FetchedPageResponse {
	return FetchedPageResponse{
		URL:               value.URL,
		Title:             value.Title,
		ContentText:       value.ContentText,
		SourceType:        value.SourceType,
		Extractor:         value.Extractor,
		SuggestedGameCode: value.SuggestedGameCode,
		Truncated:         value.Truncated,
	}
}

func presentDocuments(values []entity.Document) []DocumentResponse {
	result := make([]DocumentResponse, len(values))
	for i, value := range values {
		var failure *string
		if value.FailureCode != "" {
			copy := value.FailureCode
			failure = &copy
		}
		result[i] = DocumentResponse{
			DocumentID:    value.DocumentID,
			SourceKey:     value.SourceKey,
			Title:         value.Title,
			GameCode:      value.GameCode,
			Status:        value.Status,
			ContentLength: value.ContentLength,
			ChunksCount:   value.ChunksCount,
			CreatedAt:     formatTime(value.CreatedAt),
			UpdatedAt:     formatTime(value.UpdatedAt),
			FailureCode:   failure,
		}
	}
	return result
}
func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}
func PositiveInt(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, entity.ErrInvalidInput
	}
	return parsed, nil
}
