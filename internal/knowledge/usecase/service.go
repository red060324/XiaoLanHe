package usecase

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

var ErrForbidden = errors.New("knowledge forbidden")
var knowledgeFilterPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

type Provider interface {
	Health(context.Context) (entity.Health, error)
	Search(context.Context, entity.SearchInput) (entity.SearchResult, error)
	Create(context.Context, string, string) (entity.AcceptedDocument, error)
	Track(context.Context, string) (entity.Track, error)
	List(context.Context, entity.ListInput) (entity.DocumentList, error)
	Delete(context.Context, string) (entity.DeleteResult, error)
}

type GraphProvider interface {
	GraphLabels(context.Context) ([]string, error)
	Graph(context.Context, entity.GraphInput) (entity.GraphSnapshot, error)
}

// ScopedGraphProvider is an optional extension implemented by game-partitioned
// graph engines (such as Graphiti + FalkorDB) without breaking existing
// GraphProvider implementations.
type ScopedGraphProvider interface {
	GraphLabelsScoped(ctx context.Context, gameCode string) ([]string, error)
	GraphScoped(ctx context.Context, in entity.GraphInput) (entity.GraphSnapshot, error)
}

type URLFetcher interface {
	FetchDraft(ctx context.Context, rawURL string) (entity.FetchedPage, error)
}

type Service struct {
	provider   Provider
	urlFetcher URLFetcher
}

func NewService(provider Provider) *Service { return &Service{provider: provider} }

func (s *Service) WithURLFetcher(fetcher URLFetcher) *Service {
	s.urlFetcher = fetcher
	return s
}

func (s *Service) FetchURL(ctx context.Context, principal auth.Principal, rawURL string) (entity.FetchedPage, error) {
	if err := authorizeAdmin(principal); err != nil {
		return entity.FetchedPage{}, err
	}
	if s.urlFetcher == nil {
		return entity.FetchedPage{}, entity.ErrUnavailable
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 2048 {
		return entity.FetchedPage{}, entity.ErrInvalidInput
	}
	return s.urlFetcher.FetchDraft(ctx, rawURL)
}

func (s *Service) Ready(ctx context.Context) error {
	_, err := s.provider.Health(ctx)
	return err
}

func (s *Service) Search(ctx context.Context, in entity.SearchInput) (entity.SearchResult, error) {
	in.Query = strings.TrimSpace(in.Query)
	in.GameCode = strings.TrimSpace(in.GameCode)
	in.RegionCode = strings.TrimSpace(in.RegionCode)
	if in.Mode == "" {
		in.Mode = entity.ModeMix
	}
	if in.Limit == 0 {
		in.Limit = 5
	}
	if utf8.RuneCountInString(in.Query) < 1 || utf8.RuneCountInString(in.Query) > 100 || !in.Mode.Valid() || in.Limit < 1 || in.Limit > 10 || !optionalKnowledgeFilter(in.GameCode, 64) || !optionalKnowledgeFilter(in.RegionCode, 32) {
		return entity.SearchResult{}, entity.ErrInvalidInput
	}
	providerIn := in
	if in.GameCode != "" {
		expanded := in.Limit * 2
		if expanded > 10 {
			expanded = 10
		}
		providerIn.Limit = expanded
	}
	result, err := s.provider.Search(ctx, providerIn)
	if err != nil {
		return entity.SearchResult{}, err
	}
	if in.GameCode != "" {
		result.Items = filterEvidenceByGameCode(result.Items, in.GameCode, in.Limit)
	} else if len(result.Items) > in.Limit {
		result.Items = result.Items[:in.Limit]
	}
	return result, nil
}

// filterEvidenceByGameCode performs a source-key-first + 2-pass envelope header
// filter so LightRAG chunks, continuation chunks, entities, and relationships
// belonging to a different Game-Code never contaminate a game-scoped retrieval,
// even in global/hybrid mode without accompanying chunks.
func filterEvidenceByGameCode(items []entity.Evidence, wantGameCode string, limit int) []entity.Evidence {
	want := strings.ToLower(strings.TrimSpace(wantGameCode))
	if want == "" || len(items) == 0 {
		if len(items) > limit && limit > 0 {
			return items[:limit]
		}
		return items
	}
	matchedSources := make(map[string]bool)
	conflictSources := make(map[string]bool)
	itemCodes := make([]string, len(items))
	itemSourceConflicts := make([]bool, len(items))
	for i, ev := range items {
		sk := strings.ToLower(strings.TrimSpace(ev.SourceKey))
		if entity.SourceKeyConflictsGame(ev.SourceKey, want) {
			itemSourceConflicts[i] = true
			if sk != "" {
				conflictSources[sk] = true
			}
			continue
		}
		code := entity.ExtractSourceGameCode(ev.SourceKey)
		if code == "" {
			code = extractEnvelopeGameCode(ev.Text)
		}
		itemCodes[i] = code
		if code == "" || sk == "" {
			continue
		}
		if code == want {
			matchedSources[sk] = true
		} else {
			conflictSources[sk] = true
		}
	}

	matched := make([]entity.Evidence, 0, len(items))
	neutral := make([]entity.Evidence, 0, len(items))
	for i, ev := range items {
		if itemSourceConflicts[i] {
			continue
		}
		code := itemCodes[i]
		sk := strings.ToLower(strings.TrimSpace(ev.SourceKey))
		if code != "" && code != want {
			continue
		}
		if code == "" && sk != "" && conflictSources[sk] && !matchedSources[sk] {
			continue
		}
		if code == want || (sk != "" && matchedSources[sk]) {
			matched = append(matched, ev)
		} else {
			neutral = append(neutral, ev)
		}
	}

	out := append(matched, neutral...)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func extractEnvelopeGameCode(text string) string {
	lines := strings.Split(text, "\n")
	maxLines := len(lines)
	if maxLines > 12 {
		maxLines = 12
	}
	for i := 0; i < maxLines; i++ {
		line := strings.TrimSpace(lines[i])
		if len(line) < len("Game-Code:") {
			continue
		}
		if strings.EqualFold(line[:len("Game-Code:")], "Game-Code:") {
			return strings.ToLower(strings.TrimSpace(line[len("Game-Code:"):]))
		}
	}
	return ""
}

func (s *Service) Create(ctx context.Context, principal auth.Principal, draft entity.DocumentDraft) (entity.AcceptedDocument, error) {
	if err := authorizeAdmin(principal); err != nil {
		return entity.AcceptedDocument{}, err
	}
	_, sourceKey, envelope, err := entity.NormalizeDraft(draft)
	if err != nil {
		return entity.AcceptedDocument{}, err
	}
	accepted, err := s.provider.Create(ctx, sourceKey, envelope)
	accepted.SourceKey = sourceKey
	if err != nil {
		return accepted, err
	}
	accepted.Status = "accepted"
	return accepted, nil
}

func (s *Service) Track(ctx context.Context, principal auth.Principal, trackID string) (entity.Track, error) {
	if err := authorizeAdmin(principal); err != nil {
		return entity.Track{}, err
	}
	if !opaqueID(trackID) {
		return entity.Track{}, entity.ErrInvalidInput
	}
	return s.provider.Track(ctx, trackID)
}

func (s *Service) List(ctx context.Context, principal auth.Principal, in entity.ListInput) (entity.DocumentList, error) {
	if err := authorizeAdmin(principal); err != nil {
		return entity.DocumentList{}, err
	}
	if in.Page == 0 {
		in.Page = 1
	}
	if in.PageSize == 0 {
		in.PageSize = 20
	}
	if in.SortField == "" {
		in.SortField = "updatedAt"
	}
	if in.SortDirection == "" {
		in.SortDirection = "desc"
	}
	validSort := in.SortField == "createdAt" || in.SortField == "updatedAt" || in.SortField == "documentId" || in.SortField == "sourceKey"
	validDirection := in.SortDirection == "asc" || in.SortDirection == "desc"
	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	if in.Page < 1 || in.Page > 10_000 || in.PageSize < 10 || in.PageSize > 100 || !validSort || !validDirection || !validKnowledgeStatus(in.Status) {
		return entity.DocumentList{}, entity.ErrInvalidInput
	}
	return s.provider.List(ctx, in)
}

func (s *Service) Delete(ctx context.Context, principal auth.Principal, documentID string) (entity.DeleteResult, error) {
	if err := authorizeAdmin(principal); err != nil {
		return entity.DeleteResult{}, err
	}
	if !opaqueID(documentID) {
		return entity.DeleteResult{}, entity.ErrInvalidInput
	}
	return s.provider.Delete(ctx, documentID)
}

func (s *Service) GraphLabels(ctx context.Context, principal auth.Principal, query string, limit int) ([]string, int, error) {
	return s.GraphLabelsScoped(ctx, principal, "", query, limit)
}

func (s *Service) GraphLabelsScoped(ctx context.Context, principal auth.Principal, gameCode, query string, limit int) ([]string, int, error) {
	if err := authorizeAdmin(principal); err != nil {
		return nil, 0, err
	}
	gameCode = strings.TrimSpace(gameCode)
	if limit == 0 {
		limit = 60
	}
	if limit < 1 || limit > 200 || utf8.RuneCountInString(query) > 100 || !optionalKnowledgeFilter(gameCode, 64) {
		return nil, 0, entity.ErrInvalidInput
	}
	var (
		all []string
		err error
	)
	if sgp, ok := s.provider.(ScopedGraphProvider); ok {
		all, err = sgp.GraphLabelsScoped(ctx, gameCode)
	} else if gp, ok := s.provider.(GraphProvider); ok {
		all, err = gp.GraphLabels(ctx)
	} else {
		return nil, 0, entity.ErrUnavailable
	}
	if err != nil {
		return nil, 0, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	filtered := make([]string, 0, min(len(all), limit))
	total := 0
	for _, label := range all {
		trimmed := strings.TrimSpace(label)
		if trimmed == "" {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(trimmed), q) {
			continue
		}
		total++
		if len(filtered) < limit {
			filtered = append(filtered, trimmed)
		}
	}
	return filtered, total, nil
}

func (s *Service) Graph(ctx context.Context, principal auth.Principal, in entity.GraphInput) (entity.GraphSnapshot, error) {
	if err := authorizeAdmin(principal); err != nil {
		return entity.GraphSnapshot{}, err
	}
	sgp, hasScoped := s.provider.(ScopedGraphProvider)
	gp, hasGraph := s.provider.(GraphProvider)
	if !hasScoped && !hasGraph {
		return entity.GraphSnapshot{}, entity.ErrUnavailable
	}
	in.Label = strings.TrimSpace(in.Label)
	in.GameCode = strings.TrimSpace(in.GameCode)
	if in.Label == "" {
		in.Label = "*"
	}
	if in.MaxDepth == 0 {
		in.MaxDepth = 2
	}
	if in.MaxNodes == 0 {
		if in.Label == "*" {
			in.MaxNodes = 200
		} else {
			in.MaxNodes = 80
		}
	}
	if utf8.RuneCountInString(in.Label) > 160 || in.MaxDepth < 1 || in.MaxDepth > 3 || in.MaxNodes < 1 || in.MaxNodes > 1000 || !optionalKnowledgeFilter(in.GameCode, 64) {
		return entity.GraphSnapshot{}, entity.ErrInvalidInput
	}
	fetch := func(req entity.GraphInput) (entity.GraphSnapshot, error) {
		if hasScoped {
			return sgp.GraphScoped(ctx, req)
		}
		return gp.Graph(ctx, req)
	}
	snapshot, err := fetch(in)
	if err != nil || len(snapshot.Nodes) > 0 || in.Label == "*" {
		return snapshot, err
	}
	// Fallback: normalize whitespace/case against known labels (reusing single-game
	// ScopedGraphProvider labels when gameCode is provided).
	if resolved, ok := resolveNormalizedGraphLabel(ctx, s.provider, in.GameCode, in.Label); ok {
		in.Label = resolved
		return fetch(in)
	}
	return snapshot, nil
}

func resolveNormalizedGraphLabel(ctx context.Context, provider Provider, gameCode, target string) (string, bool) {
	normTarget := compactLower(target)
	if normTarget == "" {
		return "", false
	}
	var (
		labels []string
		err    error
	)
	if sgp, ok := provider.(ScopedGraphProvider); ok {
		labels, err = sgp.GraphLabelsScoped(ctx, gameCode)
	} else if gp, ok := provider.(GraphProvider); ok {
		labels, err = gp.GraphLabels(ctx)
	} else {
		return "", false
	}
	if err != nil {
		return "", false
	}
	for _, candidate := range labels {
		if compactLower(candidate) == normTarget {
			return strings.TrimSpace(candidate), true
		}
	}
	return "", false
}

func compactLower(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '™' || r == '®' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func authorizeAdmin(principal auth.Principal) error {
	if principal.UserID <= 0 {
		return auth.ErrUnauthenticated
	}
	if !principal.IsAdmin() {
		return ErrForbidden
	}
	return nil
}

var opaqueIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

func opaqueID(value string) bool { return opaqueIDPattern.MatchString(strings.TrimSpace(value)) }
func optionalKnowledgeFilter(value string, max int) bool {
	return value == "" || len(value) <= max && knowledgeFilterPattern.MatchString(value)
}
func validKnowledgeStatus(value string) bool {
	if value == "" {
		return true
	}
	switch value {
	case "PENDING", "PARSING", "ANALYZING", "PREPROCESSED", "PROCESSING", "PROCESSED", "FAILED":
		return true
	default:
		return false
	}
}
