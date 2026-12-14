package entity

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type Tier string

const (
	TierDirect      Tier = "T0_DIRECT"
	TierCatalogFact Tier = "T1_CATALOG_FACT"
	TierResearch    Tier = "T2_RESEARCH"
	TierPlanning    Tier = "T3_PLANNING"
	TierDeepSearch  Tier = "T4_DEEP_SEARCH"
)

func (t Tier) Valid() bool {
	return t == TierDirect || t == TierCatalogFact || t == TierResearch || t == TierPlanning
}

type ConstraintSource string

const (
	ConstraintSourceNone            ConstraintSource = ""
	ConstraintSourceTurn            ConstraintSource = "turn"
	ConstraintSourceSession         ConstraintSource = "session"
	ConstraintSourceProfileExplicit ConstraintSource = "profile_explicit"
	ConstraintSourceProfileInferred ConstraintSource = "profile_inferred"
)

type ConstraintOverrides struct {
	Hard          Constraints `json:"hard,omitempty"`
	SoftGenres    []string    `json:"softGenres,omitempty"`
	ClearedFields []string    `json:"clearedFields,omitempty"`
}

type InferredPreferences struct {
	FavoriteGenres     []string   `json:"favoriteGenres,omitempty"`
	PreferredPlatforms []string   `json:"preferredPlatforms,omitempty"`
	DislikedTags       []string   `json:"dislikedTags,omitempty"`
	UpdatedAt          *time.Time `json:"updatedAt,omitempty"`
}

type PreferenceDelta struct {
	AddGenres       []string `json:"addGenres,omitempty"`
	RemoveGenres    []string `json:"removeGenres,omitempty"`
	AddPlatforms    []string `json:"addPlatforms,omitempty"`
	RemovePlatforms []string `json:"removePlatforms,omitempty"`
	AddDisliked     []string `json:"addDisliked,omitempty"`
	RemoveDisliked  []string `json:"removeDisliked,omitempty"`
}

type EffectiveConstraints struct {
	Region          string
	RegionSource    ConstraintSource
	Currency        string
	CurrencySource  ConstraintSource
	Platforms       []string
	PlatformsSource ConstraintSource
	MaxPriceMinor   *int64
	MaxPriceSource  ConstraintSource
	SoftGenres      []string
	DislikedTags    []string
}

type DisambiguationCandidate struct {
	Slug  string  `json:"slug"`
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

type PendingDisambiguation struct {
	OriginalQuery string                    `json:"originalQuery"`
	Intent        string                    `json:"intent"`
	Region        string                    `json:"region,omitempty"`
	Currency      string                    `json:"currency,omitempty"`
	Candidates    []DisambiguationCandidate `json:"candidates"`
}

type WorkingState struct {
	SchemaVersion         int                    `json:"schemaVersion"`
	PendingDisambiguation *PendingDisambiguation `json:"pendingDisambiguation,omitempty"`
	ConstraintOverrides   ConstraintOverrides    `json:"constraintOverrides,omitempty"`
	UpdatedAt             time.Time              `json:"updatedAt,omitempty"`
}

type TriageDecision struct {
	SchemaVersion        int                 `json:"schemaVersion"`
	Tier                 Tier                `json:"tier"`
	Intent               string              `json:"intent"`
	SkillID              string              `json:"skillId"`
	SkillVersion         string              `json:"skillVersion"`
	ResponseMode         string              `json:"responseMode"`
	ResolvedQuery        string              `json:"resolvedQuery"`
	TargetGameQuery      string              `json:"targetGameQuery,omitempty"`
	ConfirmCandidateSlug string              `json:"confirmCandidateSlug,omitempty"`
	ConstraintOverrides  ConstraintOverrides `json:"constraintOverrides,omitempty"`
	Units                []QueryUnit         `json:"units,omitempty"`
}

func (d TriageDecision) Validate(allowedSources map[QuerySource]bool, allowedModes map[LightRAGMode]bool, webEnabled bool) error {
	if (d.SchemaVersion != 1 && d.SchemaVersion != 2) || !d.Tier.Valid() || !token(d.Intent, 64) || !token(d.SkillID, 64) || !version(d.SkillVersion) || !token(d.ResponseMode, 64) {
		return ErrInvalidAgentContract
	}
	resolved := strings.TrimSpace(d.ResolvedQuery)
	if utf8.RuneCountInString(resolved) < 1 || utf8.RuneCountInString(resolved) > 500 {
		return ErrInvalidAgentContract
	}
	if d.Tier == TierDirect {
		if len(d.Units) > 0 {
			return ErrInvalidAgentContract
		}
		return nil
	}
	if d.Tier == TierCatalogFact {
		if strings.TrimSpace(d.TargetGameQuery) == "" && strings.TrimSpace(d.ConfirmCandidateSlug) == "" {
			return ErrInvalidAgentContract
		}
		return nil
	}
	if len(d.Units) < 1 || len(d.Units) > 4 {
		return ErrInvalidAgentContract
	}
	plan := QueryPlan{SchemaVersion: AgentSchemaVersion, Units: d.Units}
	if err := plan.Validate(allowedSources, allowedModes, webEnabled); err != nil {
		return err
	}
	if countUniqueFacets(d.Units) > 8 {
		return ErrInvalidAgentContract
	}
	return nil
}

func countUniqueFacets(units []QueryUnit) int {
	seen := make(map[string]bool, 8)
	for _, unit := range units {
		for _, facet := range unit.RequiredFacets {
			seen[strings.ToLower(strings.TrimSpace(facet))] = true
		}
	}
	return len(seen)
}

// MergeEffectiveConstraints deterministically resolves active constraints using
// strict priority: turn overrides > session overrides > explicit profile >
// inferred profile (only when autoMemoryEnabled is true).
func MergeEffectiveConstraints(
	turn ConstraintOverrides,
	session ConstraintOverrides,
	profile Profile,
	inferred InferredPreferences,
	autoMemoryEnabled bool,
) EffectiveConstraints {
	cleared := make(map[string]bool, len(turn.ClearedFields)+len(session.ClearedFields))
	for _, f := range session.ClearedFields {
		cleared[strings.ToLower(strings.TrimSpace(f))] = true
	}
	for _, f := range turn.ClearedFields {
		cleared[strings.ToLower(strings.TrimSpace(f))] = true
	}

	var out EffectiveConstraints

	// Region
	switch {
	case strings.TrimSpace(turn.Hard.Region) != "":
		out.Region = strings.ToUpper(strings.TrimSpace(turn.Hard.Region))
		out.RegionSource = ConstraintSourceTurn
	case !cleared["region"] && strings.TrimSpace(session.Hard.Region) != "":
		out.Region = strings.ToUpper(strings.TrimSpace(session.Hard.Region))
		out.RegionSource = ConstraintSourceSession
	case !cleared["region"] && strings.TrimSpace(profile.DefaultRegion) != "":
		out.Region = strings.ToUpper(strings.TrimSpace(profile.DefaultRegion))
		out.RegionSource = ConstraintSourceProfileExplicit
	}

	// Currency
	switch {
	case strings.TrimSpace(turn.Hard.Currency) != "":
		out.Currency = strings.ToUpper(strings.TrimSpace(turn.Hard.Currency))
		out.CurrencySource = ConstraintSourceTurn
	case !cleared["currency"] && strings.TrimSpace(session.Hard.Currency) != "":
		out.Currency = strings.ToUpper(strings.TrimSpace(session.Hard.Currency))
		out.CurrencySource = ConstraintSourceSession
	case !cleared["currency"] && strings.TrimSpace(profile.Currency) != "":
		out.Currency = strings.ToUpper(strings.TrimSpace(profile.Currency))
		out.CurrencySource = ConstraintSourceProfileExplicit
	}

	// MaxPriceMinor
	switch {
	case turn.Hard.MaxPriceMinor != nil && *turn.Hard.MaxPriceMinor > 0:
		v := *turn.Hard.MaxPriceMinor
		out.MaxPriceMinor = &v
		out.MaxPriceSource = ConstraintSourceTurn
	case !cleared["max_price"] && !cleared["maxpriceminor"] && session.Hard.MaxPriceMinor != nil && *session.Hard.MaxPriceMinor > 0:
		v := *session.Hard.MaxPriceMinor
		out.MaxPriceMinor = &v
		out.MaxPriceSource = ConstraintSourceSession
	case !cleared["max_price"] && !cleared["maxpriceminor"] && profile.MaxPriceMinor != nil && *profile.MaxPriceMinor > 0:
		v := *profile.MaxPriceMinor
		out.MaxPriceMinor = &v
		out.MaxPriceSource = ConstraintSourceProfileExplicit
	}

	// Platforms
	switch {
	case len(turn.Hard.Platforms) > 0:
		out.Platforms = normalizeStringTokens(turn.Hard.Platforms)
		out.PlatformsSource = ConstraintSourceTurn
	case !cleared["platforms"] && len(session.Hard.Platforms) > 0:
		out.Platforms = normalizeStringTokens(session.Hard.Platforms)
		out.PlatformsSource = ConstraintSourceSession
	case !cleared["platforms"] && len(profile.PreferredPlatforms) > 0:
		out.Platforms = normalizeStringTokens(profile.PreferredPlatforms)
		out.PlatformsSource = ConstraintSourceProfileExplicit
	case !cleared["platforms"] && autoMemoryEnabled && len(inferred.PreferredPlatforms) > 0:
		out.Platforms = normalizeStringTokens(inferred.PreferredPlatforms)
		out.PlatformsSource = ConstraintSourceProfileInferred
	}

	// Soft genres (additive priority: turn -> session -> explicit -> inferred if enabled)
	genreSeen := map[string]bool{}
	appendGenres := func(items []string) {
		for _, item := range normalizeStringTokens(items) {
			if !genreSeen[item] {
				genreSeen[item] = true
				out.SoftGenres = append(out.SoftGenres, item)
			}
		}
	}
	appendGenres(turn.SoftGenres)
	if !cleared["genres"] {
		appendGenres(session.SoftGenres)
		appendGenres(profile.FavoriteGenres)
		if autoMemoryEnabled {
			appendGenres(inferred.FavoriteGenres)
		}
	}

	if autoMemoryEnabled && len(inferred.DislikedTags) > 0 {
		out.DislikedTags = normalizeStringTokens(inferred.DislikedTags)
	}
	return out
}

func normalizeStringTokens(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		norm := strings.ToLower(strings.TrimSpace(value))
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out
}

var inlineCitationPattern = regexp.MustCompile(`\[(ev_[1-9][0-9]*)\]`)

// ExtractCitedEvidenceIDs returns unique valid evidence IDs referenced inline in
// answer text in order of first appearance.
func ExtractCitedEvidenceIDs(answer string, valid map[string]Evidence) []string {
	matches := inlineCitationPattern.FindAllStringSubmatch(answer, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		id := match[1]
		if _, ok := valid[id]; !ok || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// SanitizeUnknownCitations removes inline [ev_X] markers whose IDs were not
// issued by the server for the current run.
func SanitizeUnknownCitations(answer string, valid map[string]Evidence) string {
	return inlineCitationPattern.ReplaceAllStringFunc(answer, func(token string) string {
		id := strings.TrimSuffix(strings.TrimPrefix(token, "["), "]")
		if _, ok := valid[id]; ok {
			return token
		}
		return ""
	})
}
