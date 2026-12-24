package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	GraphAliasCategorySingleAlias = "compatible_single_alias"
	GraphAliasCategoryMultiAlias  = "compatible_multi_alias"
	GraphAliasCategoryOverride    = "override_merge"
	GraphAliasCategoryBrand       = "brand_alias"

	GraphAliasStatusKeepSeparate          = "resolved_keep_separate"
	GraphAliasStatusAlreadySatisfiedSplit = "already_satisfied_keep_separate"
	GraphAliasStatusAlreadySatisfied      = "already_satisfied"

	singleAliasRiskNote = "single-alias bare+bracket pair; verify both names refer to the same in-game concept before apply"
)

var trailingBracketPattern = regexp.MustCompile(`^(.*?)\s*[（(]([^（）()]*)[)）]\s*$`)

type GraphEntityRecord struct {
	Name      string `json:"name"`
	SourceKey string `json:"sourceKey"`
}

type GraphAliasOverrideFile struct {
	Version int                       `json:"version"`
	Groups  []GraphAliasOverrideGroup `json:"groups"`
}

type GraphAliasOverrideGroup struct {
	Game   string                `json:"game"`
	Names  []string              `json:"names"`
	Merges []GraphAliasMergeSpec `json:"merges"`
	Reason string                `json:"reason,omitempty"`
}

type GraphAliasMergeSpec struct {
	Target  string   `json:"target"`
	Sources []string `json:"sources"`
}

type GraphAliasMergeAction struct {
	Game     string   `json:"game"`
	Base     string   `json:"base"`
	Target   string   `json:"target"`
	Sources  []string `json:"sources"`
	Category string   `json:"category"`
	RiskNote string   `json:"riskNote,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

type GraphAliasReviewGroup struct {
	Game   string   `json:"game,omitempty"`
	Base   string   `json:"base"`
	Names  []string `json:"names"`
	Reason string   `json:"reason"`
}

type GraphAliasResolvedGroup struct {
	Game   string   `json:"game"`
	Base   string   `json:"base"`
	Names  []string `json:"names"`
	Status string   `json:"status"`
	Reason string   `json:"reason,omitempty"`
}

type GraphAliasInvalidOverride struct {
	Game   string   `json:"game,omitempty"`
	Base   string   `json:"base,omitempty"`
	Names  []string `json:"names,omitempty"`
	Reason string   `json:"reason"`
}

type GraphAliasPlanSummary struct {
	TotalEntities         int `json:"totalEntities"`
	CandidateEntities     int `json:"candidateEntities"`
	MergeGroupCount       int `json:"mergeGroupCount"`
	MergeSourceCount      int `json:"mergeSourceCount"`
	SingleAliasGroupCount int `json:"singleAliasGroupCount"`
	ReviewGroupCount      int `json:"reviewGroupCount"`
	ResolvedSeparateCount int `json:"resolvedSeparateCount"`
	AlreadySatisfiedCount int `json:"alreadySatisfiedCount"`
	InvalidOverrideCount  int `json:"invalidOverrideCount"`
}

type GraphAliasPlan struct {
	PlanDigest       string                      `json:"planDigest"`
	Summary          GraphAliasPlanSummary       `json:"summary"`
	Merges           []GraphAliasMergeAction     `json:"merges"`
	ReviewGroups     []GraphAliasReviewGroup     `json:"reviewGroups"`
	ResolvedGroups   []GraphAliasResolvedGroup   `json:"resolvedGroups"`
	InvalidOverrides []GraphAliasInvalidOverride `json:"invalidOverrides"`
}

func ParseGraphAliasOverrides(raw []byte) (*GraphAliasOverrideFile, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, errors.New("overrides JSON is empty")
	}
	var out GraphAliasOverrideFile
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("parse overrides JSON: %w", err)
	}
	if out.Version != 1 {
		return nil, fmt.Errorf("unsupported overrides version %d (want 1)", out.Version)
	}
	return &out, nil
}

// SplitGraphEntityName splits an entity name into its base name and an optional
// single trailing ASCII or full-width parenthesized alias. When the prefix
// before the bracket is empty (e.g. "(Alias)"), the entire trimmed name is kept
// as the base with no alias.
func SplitGraphEntityName(name string) (base, alias string, hasAlias bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", "", false
	}
	m := trailingBracketPattern.FindStringSubmatch(trimmed)
	if len(m) == 3 {
		prefix := strings.TrimSpace(m[1])
		if prefix != "" {
			return prefix, strings.TrimSpace(m[2]), true
		}
	}
	return trimmed, "", false
}

// NormalizeGraphAlias normalizes a bracketed alias for deterministic
// compatibility checks. It records whether the alias ended with an ASCII "..."
// or Unicode "…" ellipsis and strips trailing plural "s" only on words of
// length >= 4 that do not end in "ss", "us", or "is".
func NormalizeGraphAlias(alias string) (norm string, truncated bool) {
	s := strings.TrimSpace(alias)
	truncated = strings.HasSuffix(s, "...") || strings.HasSuffix(s, "…")
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "…", "")
	s = strings.ReplaceAll(s, "...", "")
	s = strings.Trim(s, " \t\r\n.")
	if len(s) >= 4 && strings.HasSuffix(s, "s") &&
		!strings.HasSuffix(s, "ss") &&
		!strings.HasSuffix(s, "us") &&
		!strings.HasSuffix(s, "is") {
		s = s[:len(s)-1]
	}
	return s, truncated
}

func IsBrandEntityBase(base string) bool {
	b := strings.TrimSpace(base)
	return b == "小蓝盒" || strings.EqualFold(b, "xiaolanhe")
}

// StrictSingleGameCode requires sourceKey to consist of one or more <SEP>-separated
// segments where EVERY segment is a game-scoped managed source key belonging to
// the exact same canonical game slug. Empty, unscoped, legacy, or cross-game
// source keys return ("", false).
func StrictSingleGameCode(sourceKey string) (string, bool) {
	trimmed := strings.TrimSpace(sourceKey)
	if trimmed == "" {
		return "", false
	}
	parts := strings.Split(trimmed, "<SEP>")
	var found string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return "", false
		}
		m := gameScopedKeyPattern.FindStringSubmatch(part)
		if len(m) != 2 {
			return "", false
		}
		if found == "" {
			found = m[1]
		} else if found != m[1] {
			return "", false
		}
	}
	if found == "" {
		return "", false
	}
	return found, true
}

// GraphAliasCandidateNames selects the minimal deterministic subset of graph
// labels whose source file_paths must be fetched to compute an alias plan:
// 1. Entities sharing a base name with at least one other entity
// 2. Brand-misnamed entities (base "小蓝盒" / "XiaoLanHe")
// 3. Entities whose normalized alias matches a brand-misnamed entity's alias
// 4. Entities named in loaded overrides (to verify already_satisfied single targets)
func GraphAliasCandidateNames(allNames []string, overrides *GraphAliasOverrideFile) []string {
	baseCount := make(map[string]int, len(allNames))
	brandAliases := make(map[string]bool)
	uniqueNames := make(map[string]bool, len(allNames))
	for _, raw := range allNames {
		name := strings.TrimSpace(raw)
		if name == "" || uniqueNames[name] {
			continue
		}
		uniqueNames[name] = true
		base, alias, hasAlias := SplitGraphEntityName(name)
		if IsBrandEntityBase(base) {
			if hasAlias {
				if norm, _ := NormalizeGraphAlias(alias); norm != "" {
					brandAliases[norm] = true
				}
			}
		} else {
			baseCount[base]++
		}
	}

	overrideNames := make(map[string]bool)
	if overrides != nil && overrides.Version == 1 {
		for _, g := range overrides.Groups {
			for _, n := range g.Names {
				if trimmed := strings.TrimSpace(n); trimmed != "" {
					overrideNames[trimmed] = true
				}
			}
		}
	}

	candidates := make([]string, 0)
	for name := range uniqueNames {
		base, alias, hasAlias := SplitGraphEntityName(name)
		if IsBrandEntityBase(base) || baseCount[base] > 1 || overrideNames[name] {
			candidates = append(candidates, name)
			continue
		}
		if hasAlias && len(brandAliases) > 0 {
			if norm, _ := NormalizeGraphAlias(alias); norm != "" && brandAliases[norm] {
				candidates = append(candidates, name)
			}
		}
	}
	sort.Strings(candidates)
	return candidates
}

type gameBaseKey struct {
	game string
	base string
}

type validatedOverride struct {
	key       gameBaseKey
	names     []string
	nameSet   map[string]bool
	merges    []GraphAliasMergeSpec
	surviving []string
	survSet   map[string]bool
	reason    string
	matched   bool
}

func PlanGraphAliasMerges(records []GraphEntityRecord, overrides *GraphAliasOverrideFile, totalEntities int) GraphAliasPlan {
	// Deduplicate records deterministically by trimmed name.
	byName := make(map[string]GraphEntityRecord, len(records))
	for _, rec := range records {
		name := strings.TrimSpace(rec.Name)
		if name == "" {
			continue
		}
		byName[name] = GraphEntityRecord{Name: name, SourceKey: strings.TrimSpace(rec.SourceKey)}
	}
	sortedNames := make([]string, 0, len(byName))
	for name := range byName {
		sortedNames = append(sortedNames, name)
	}
	sort.Strings(sortedNames)

	if totalEntities < len(sortedNames) {
		totalEntities = len(sortedNames)
	}

	unscopedByBase := make(map[string][]string)
	brandByGame := make(map[string][]string)
	normalByKey := make(map[gameBaseKey][]string)
	nonBrandByGame := make(map[string][]string)

	for _, name := range sortedNames {
		rec := byName[name]
		base, _, _ := SplitGraphEntityName(name)
		game, ok := StrictSingleGameCode(rec.SourceKey)
		if !ok {
			unscopedByBase[base] = append(unscopedByBase[base], name)
			continue
		}
		if IsBrandEntityBase(base) {
			brandByGame[game] = append(brandByGame[game], name)
			continue
		}
		key := gameBaseKey{game: game, base: base}
		normalByKey[key] = append(normalByKey[key], name)
		nonBrandByGame[game] = append(nonBrandByGame[game], name)
	}

	plan := GraphAliasPlan{
		Merges:           []GraphAliasMergeAction{},
		ReviewGroups:     []GraphAliasReviewGroup{},
		ResolvedGroups:   []GraphAliasResolvedGroup{},
		InvalidOverrides: []GraphAliasInvalidOverride{},
	}

	// Emit review groups for unscoped/cross-game records.
	unscopedBases := make([]string, 0, len(unscopedByBase))
	for b := range unscopedByBase {
		unscopedBases = append(unscopedBases, b)
	}
	sort.Strings(unscopedBases)
	for _, b := range unscopedBases {
		names := unscopedByBase[b]
		sort.Strings(names)
		plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
			Base:   b,
			Names:  names,
			Reason: "cross_game_or_unscoped",
		})
	}

	// Validate overrides up front.
	validOverrides := make(map[gameBaseKey]*validatedOverride)
	invalidOverrideReasons := make(map[gameBaseKey]string)
	if overrides != nil {
		if overrides.Version != 1 {
			plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
				Reason: fmt.Sprintf("invalid_version:%d", overrides.Version),
			})
		} else {
			seenOverrideKeys := make(map[gameBaseKey]bool)
			for _, grp := range overrides.Groups {
				vo, invReason, key := validateOverrideGroup(grp)
				if invReason != "" {
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   strings.TrimSpace(grp.Game),
						Base:   key.base,
						Names:  sortedDedup(grp.Names),
						Reason: invReason,
					})
					if key.game != "" && key.base != "" {
						invalidOverrideReasons[key] = invReason
					}
					continue
				}
				if seenOverrideKeys[vo.key] {
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   vo.key.game,
						Base:   vo.key.base,
						Names:  vo.names,
						Reason: "duplicate_group",
					})
					delete(validOverrides, vo.key)
					invalidOverrideReasons[vo.key] = "duplicate_group"
					continue
				}
				seenOverrideKeys[vo.key] = true
				validOverrides[vo.key] = vo
			}
		}
	}

	// Track per-game entity resolution state for step 7 brand matching.
	type entityResolution struct {
		status string // "merged", "resolved", "review", "standalone"
		target string
	}
	resolutions := make(map[string]map[string]entityResolution)
	setRes := func(game, name, status, target string) {
		if resolutions[game] == nil {
			resolutions[game] = make(map[string]entityResolution)
		}
		resolutions[game][name] = entityResolution{status: status, target: target}
	}

	// Map (game, target) -> index in plan.Merges so brand entities can coalesce cleanly.
	type mergeTargetKey struct {
		game   string
		target string
	}
	mergeIdxByTarget := make(map[mergeTargetKey]int)
	addOrCoalesceMerge := func(action GraphAliasMergeAction) {
		action.Sources = filterOutTarget(sortedDedup(action.Sources), action.Target)
		if len(action.Sources) == 0 {
			return
		}
		mk := mergeTargetKey{game: action.Game, target: action.Target}
		if idx, exists := mergeIdxByTarget[mk]; exists {
			combined := append(plan.Merges[idx].Sources, action.Sources...)
			plan.Merges[idx].Sources = filterOutTarget(sortedDedup(combined), action.Target)
			return
		}
		mergeIdxByTarget[mk] = len(plan.Merges)
		plan.Merges = append(plan.Merges, action)
	}

	// Sort all (game, base) keys deterministically.
	keys := make([]gameBaseKey, 0, len(normalByKey))
	for k := range normalByKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].game != keys[j].game {
			return keys[i].game < keys[j].game
		}
		return keys[i].base < keys[j].base
	})

	for _, key := range keys {
		members := sortedDedup(normalByKey[key])
		if len(members) == 1 {
			setRes(key.game, members[0], "standalone", members[0])
			continue
		}

		// Fail-closed if an invalid override targeted this group.
		if invReason, hasInv := invalidOverrideReasons[key]; hasInv {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   key.game,
				Base:   key.base,
				Names:  members,
				Reason: "invalid_override:" + invReason,
			})
			for _, m := range members {
				setRes(key.game, m, "review", "")
			}
			continue
		}

		// Step 6: Overrides take precedence over automatic compatibility rules.
		if ov, hasOv := validOverrides[key]; hasOv {
			ov.matched = true
			switch {
			case stringSlicesEqual(members, ov.names):
				if compat, _ := isAutoCompatible(ov.names); compat {
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   key.game,
						Base:   key.base,
						Names:  ov.names,
						Reason: "targets_compatible_group",
					})
					plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
						Game:   key.game,
						Base:   key.base,
						Names:  members,
						Reason: "invalid_override:targets_compatible_group",
					})
					for _, m := range members {
						setRes(key.game, m, "review", "")
					}
				} else if len(ov.merges) == 0 {
					plan.ResolvedGroups = append(plan.ResolvedGroups, GraphAliasResolvedGroup{
						Game:   key.game,
						Base:   key.base,
						Names:  members,
						Status: GraphAliasStatusKeepSeparate,
						Reason: ov.reason,
					})
					for _, m := range members {
						setRes(key.game, m, "resolved", m)
					}
				} else {
					mergedSources := make(map[string]string)
					for _, ms := range ov.merges {
						addOrCoalesceMerge(GraphAliasMergeAction{
							Game:     key.game,
							Base:     key.base,
							Target:   ms.Target,
							Sources:  ms.Sources,
							Category: GraphAliasCategoryOverride,
							Reason:   ov.reason,
						})
						for _, s := range ms.Sources {
							mergedSources[s] = ms.Target
						}
					}
					for _, m := range members {
						if tgt, isSrc := mergedSources[m]; isSrc {
							setRes(key.game, m, "merged", tgt)
						} else {
							setRes(key.game, m, "resolved", m)
						}
					}
				}

			case len(ov.merges) > 0 && len(ov.surviving) >= 2 && stringSlicesEqual(members, ov.surviving):
				// Partial merge already completed; protect remaining keep-separate pair from single-alias auto-merge.
				plan.ResolvedGroups = append(plan.ResolvedGroups, GraphAliasResolvedGroup{
					Game:   key.game,
					Base:   key.base,
					Names:  members,
					Status: GraphAliasStatusAlreadySatisfiedSplit,
					Reason: ov.reason,
				})
				for _, m := range members {
					setRes(key.game, m, "resolved", m)
				}

			case len(ov.merges) > 0 && isStrictBetween(ov.survSet, members, ov.nameSet):
				// Mid-execution partial subset: emit only remaining merges whose target and sources are still present.
				memberSet := makeSet(members)
				mergedSources := make(map[string]string)
				emitted := 0
				for _, ms := range ov.merges {
					if !memberSet[ms.Target] {
						continue
					}
					var remSources []string
					for _, s := range ms.Sources {
						if memberSet[s] {
							remSources = append(remSources, s)
						}
					}
					if len(remSources) == 0 {
						continue
					}
					addOrCoalesceMerge(GraphAliasMergeAction{
						Game:     key.game,
						Base:     key.base,
						Target:   ms.Target,
						Sources:  remSources,
						Category: GraphAliasCategoryOverride,
						Reason:   ov.reason,
					})
					emitted++
					for _, s := range remSources {
						mergedSources[s] = ms.Target
					}
				}
				if emitted == 0 {
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   key.game,
						Base:   key.base,
						Names:  ov.names,
						Reason: "member_mismatch",
					})
					plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
						Game:   key.game,
						Base:   key.base,
						Names:  members,
						Reason: "invalid_override:member_mismatch",
					})
					for _, m := range members {
						setRes(key.game, m, "review", "")
					}
				} else {
					for _, m := range members {
						if tgt, isSrc := mergedSources[m]; isSrc {
							setRes(key.game, m, "merged", tgt)
						} else {
							setRes(key.game, m, "resolved", m)
						}
					}
				}

			default:
				plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
					Game:   key.game,
					Base:   key.base,
					Names:  ov.names,
					Reason: "member_mismatch",
				})
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   key.game,
					Base:   key.base,
					Names:  members,
					Reason: "invalid_override:member_mismatch",
				})
				for _, m := range members {
					setRes(key.game, m, "review", "")
				}
			}
			continue
		}

		// Step 4 & 5: Automatic compatibility check & canonical target selection (U6).
		compat, singleAlias := isAutoCompatible(members)
		if !compat {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   key.game,
				Base:   key.base,
				Names:  members,
				Reason: "incompatible_aliases",
			})
			for _, m := range members {
				setRes(key.game, m, "review", "")
			}
			continue
		}
		target := pickCanonicalTarget(members)
		sources := filterOutTarget(members, target)
		category := GraphAliasCategoryMultiAlias
		riskNote := ""
		if singleAlias {
			category = GraphAliasCategorySingleAlias
			riskNote = singleAliasRiskNote
		}
		addOrCoalesceMerge(GraphAliasMergeAction{
			Game:     key.game,
			Base:     key.base,
			Target:   target,
			Sources:  sources,
			Category: category,
			RiskNote: riskNote,
		})
		for _, m := range members {
			if m == target {
				setRes(key.game, m, "resolved", target)
			} else {
				setRes(key.game, m, "merged", target)
			}
		}
	}

	// Check unmatched valid overrides (lone surviving target -> already_satisfied; else group_not_found).
	unmatchedKeys := make([]gameBaseKey, 0)
	for k, ov := range validOverrides {
		if !ov.matched {
			unmatchedKeys = append(unmatchedKeys, k)
		}
	}
	sort.Slice(unmatchedKeys, func(i, j int) bool {
		if unmatchedKeys[i].game != unmatchedKeys[j].game {
			return unmatchedKeys[i].game < unmatchedKeys[j].game
		}
		return unmatchedKeys[i].base < unmatchedKeys[j].base
	})
	for _, k := range unmatchedKeys {
		ov := validOverrides[k]
		if len(ov.merges) > 0 && len(ov.surviving) == 1 {
			loneTarget := ov.surviving[0]
			if existing := normalByKey[k]; len(existing) == 1 && existing[0] == loneTarget {
				plan.ResolvedGroups = append(plan.ResolvedGroups, GraphAliasResolvedGroup{
					Game:   k.game,
					Base:   k.base,
					Names:  []string{loneTarget},
					Status: GraphAliasStatusAlreadySatisfied,
					Reason: ov.reason,
				})
				continue
			}
		}
		plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
			Game:   k.game,
			Base:   k.base,
			Names:  ov.names,
			Reason: "group_not_found",
		})
	}

	// Step 7: Brand-name resolution (excluded from step 3 normal grouping).
	brandGames := make([]string, 0, len(brandByGame))
	for g := range brandByGame {
		brandGames = append(brandGames, g)
	}
	sort.Strings(brandGames)
	for _, game := range brandGames {
		brands := sortedDedup(brandByGame[game])
		// Build alias index for non-brand entities in this game.
		aliasIndex := make(map[string][]string)
		for _, cand := range nonBrandByGame[game] {
			_, alias, hasAlias := SplitGraphEntityName(cand)
			if !hasAlias {
				continue
			}
			norm, _ := NormalizeGraphAlias(alias)
			if norm == "" {
				continue
			}
			aliasIndex[norm] = append(aliasIndex[norm], cand)
		}
		for _, bName := range brands {
			base, alias, hasAlias := SplitGraphEntityName(bName)
			norm, _ := NormalizeGraphAlias(alias)
			if !hasAlias || norm == "" {
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   game,
					Base:   base,
					Names:  []string{bName},
					Reason: "brand_empty_alias",
				})
				continue
			}
			matches := aliasIndex[norm]
			if len(matches) == 0 {
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   game,
					Base:   base,
					Names:  []string{bName},
					Reason: "brand_no_match",
				})
				continue
			}
			targetSet := make(map[string]bool)
			inReview := false
			for _, m := range matches {
				res, ok := resolutions[game][m]
				if !ok {
					targetSet[m] = true
					continue
				}
				if res.status == "review" {
					inReview = true
					break
				}
				targetSet[res.target] = true
			}
			if inReview {
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   game,
					Base:   base,
					Names:  []string{bName},
					Reason: "brand_target_in_review",
				})
				continue
			}
			if len(targetSet) != 1 {
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   game,
					Base:   base,
					Names:  []string{bName},
					Reason: "brand_ambiguous_match",
				})
				continue
			}
			var target string
			for t := range targetSet {
				target = t
			}
			addOrCoalesceMerge(GraphAliasMergeAction{
				Game:     game,
				Base:     base,
				Target:   target,
				Sources:  []string{bName},
				Category: GraphAliasCategoryBrand,
				Reason:   "brand_name_matched_by_alias",
			})
		}
	}

	// Final deterministic sorting.
	sort.Slice(plan.Merges, func(i, j int) bool {
		if plan.Merges[i].Game != plan.Merges[j].Game {
			return plan.Merges[i].Game < plan.Merges[j].Game
		}
		if plan.Merges[i].Target != plan.Merges[j].Target {
			return plan.Merges[i].Target < plan.Merges[j].Target
		}
		return plan.Merges[i].Base < plan.Merges[j].Base
	})
	sort.Slice(plan.ReviewGroups, func(i, j int) bool {
		if plan.ReviewGroups[i].Game != plan.ReviewGroups[j].Game {
			return plan.ReviewGroups[i].Game < plan.ReviewGroups[j].Game
		}
		if plan.ReviewGroups[i].Base != plan.ReviewGroups[j].Base {
			return plan.ReviewGroups[i].Base < plan.ReviewGroups[j].Base
		}
		if len(plan.ReviewGroups[i].Names) > 0 && len(plan.ReviewGroups[j].Names) > 0 {
			return plan.ReviewGroups[i].Names[0] < plan.ReviewGroups[j].Names[0]
		}
		return plan.ReviewGroups[i].Reason < plan.ReviewGroups[j].Reason
	})
	sort.Slice(plan.ResolvedGroups, func(i, j int) bool {
		if plan.ResolvedGroups[i].Game != plan.ResolvedGroups[j].Game {
			return plan.ResolvedGroups[i].Game < plan.ResolvedGroups[j].Game
		}
		return plan.ResolvedGroups[i].Base < plan.ResolvedGroups[j].Base
	})
	sort.Slice(plan.InvalidOverrides, func(i, j int) bool {
		if plan.InvalidOverrides[i].Game != plan.InvalidOverrides[j].Game {
			return plan.InvalidOverrides[i].Game < plan.InvalidOverrides[j].Game
		}
		if plan.InvalidOverrides[i].Base != plan.InvalidOverrides[j].Base {
			return plan.InvalidOverrides[i].Base < plan.InvalidOverrides[j].Base
		}
		return plan.InvalidOverrides[i].Reason < plan.InvalidOverrides[j].Reason
	})

	// Compute summary counts.
	summary := GraphAliasPlanSummary{
		TotalEntities:        totalEntities,
		CandidateEntities:    len(sortedNames),
		MergeGroupCount:      len(plan.Merges),
		ReviewGroupCount:     len(plan.ReviewGroups),
		InvalidOverrideCount: len(plan.InvalidOverrides),
	}
	for _, m := range plan.Merges {
		summary.MergeSourceCount += len(m.Sources)
		if m.Category == GraphAliasCategorySingleAlias {
			summary.SingleAliasGroupCount++
		}
	}
	for _, rg := range plan.ResolvedGroups {
		if rg.Status == GraphAliasStatusKeepSeparate || rg.Status == GraphAliasStatusAlreadySatisfiedSplit {
			summary.ResolvedSeparateCount++
		}
		if rg.Status == GraphAliasStatusAlreadySatisfied || rg.Status == GraphAliasStatusAlreadySatisfiedSplit {
			summary.AlreadySatisfiedCount++
		}
	}
	plan.Summary = summary
	plan.PlanDigest = computePlanDigest(plan)
	return plan
}

func validateOverrideGroup(grp GraphAliasOverrideGroup) (*validatedOverride, string, gameBaseKey) {
	game := strings.ToLower(strings.TrimSpace(grp.Game))
	names := sortedDedup(grp.Names)
	var base string
	for _, n := range names {
		b, _, _ := SplitGraphEntityName(n)
		if base == "" {
			base = b
		} else if b != base {
			return nil, "mixed_bases", gameBaseKey{game: game, base: base}
		}
	}
	key := gameBaseKey{game: game, base: base}
	if game == "" {
		return nil, "empty_game", key
	}
	if len(names) < 2 {
		return nil, "too_few_names", key
	}
	if IsBrandEntityBase(base) {
		return nil, "brand_base_not_allowed", key
	}
	nameSet := makeSet(names)
	seenTargets := make(map[string]bool)
	seenSources := make(map[string]bool)
	cleanMerges := make([]GraphAliasMergeSpec, 0, len(grp.Merges))
	for _, ms := range grp.Merges {
		target := strings.TrimSpace(ms.Target)
		if target == "" {
			return nil, "empty_target", key
		}
		if !nameSet[target] {
			return nil, "target_not_in_names", key
		}
		if seenTargets[target] {
			return nil, "duplicate_target", key
		}
		seenTargets[target] = true

		sources := sortedDedup(ms.Sources)
		if len(sources) == 0 {
			return nil, "empty_sources", key
		}
		for _, s := range sources {
			if !nameSet[s] {
				return nil, "source_not_in_names", key
			}
			if s == target {
				return nil, "target_in_sources", key
			}
			if seenSources[s] {
				return nil, "overlapping_sources", key
			}
			seenSources[s] = true
		}
		cleanMerges = append(cleanMerges, GraphAliasMergeSpec{Target: target, Sources: sources})
	}
	for t := range seenTargets {
		if seenSources[t] {
			return nil, "target_in_sources", key
		}
	}
	sort.Slice(cleanMerges, func(i, j int) bool {
		return cleanMerges[i].Target < cleanMerges[j].Target
	})
	surviving := make([]string, 0, len(names))
	for _, n := range names {
		if !seenSources[n] {
			surviving = append(surviving, n)
		}
	}
	return &validatedOverride{
		key:       key,
		names:     names,
		nameSet:   nameSet,
		merges:    cleanMerges,
		surviving: surviving,
		survSet:   makeSet(surviving),
		reason:    strings.TrimSpace(grp.Reason),
	}, "", key
}

// isAutoCompatible checks whether a same-(game, base) group can be merged
// automatically under the strict word-boundary/truncation compatibility rules.
func isAutoCompatible(members []string) (compatible bool, singleAlias bool) {
	type parsedAlias struct {
		norm      string
		truncated bool
	}
	var aliases []parsedAlias
	hasBare := false
	for _, m := range members {
		_, alias, hasAlias := SplitGraphEntityName(m)
		if !hasAlias {
			hasBare = true
			continue
		}
		norm, trunc := NormalizeGraphAlias(alias)
		if norm == "" {
			// Empty normalized alias (e.g. "(...)", "（）", "( )") must never match as prefix.
			return false, false
		}
		aliases = append(aliases, parsedAlias{norm: norm, truncated: trunc})
	}
	if len(aliases) == 0 {
		return false, false
	}
	if len(aliases) == 1 && hasBare {
		return true, true
	}
	for i := 0; i < len(aliases); i++ {
		for j := i + 1; j < len(aliases); j++ {
			if !aliasesPairCompatible(aliases[i].norm, aliases[i].truncated, aliases[j].norm, aliases[j].truncated) {
				return false, false
			}
		}
	}
	return true, false
}

func aliasesPairCompatible(s1 string, t1 bool, s2 string, t2 bool) bool {
	if s1 == "" || s2 == "" {
		return false
	}
	if s1 == s2 {
		return true
	}
	short, shortTrunc, long := s1, t1, s2
	if len(s2) < len(s1) {
		short, shortTrunc, long = s2, t2, s1
	}
	if !strings.HasPrefix(long, short) {
		return false
	}
	if shortTrunc {
		return true
	}
	next := long[len(short)]
	return next == ' ' || next == ',' || next == ':' || next == '-'
}

// pickCanonicalTarget implements U6: prefer the bare Chinese name if present;
// otherwise pick the non-truncated alias with shortest normalized length
// (tie-break by raw name lexicographically); if all members are truncated,
// apply the same shortest-normalized / raw-lex rule across all members.
func pickCanonicalTarget(members []string) string {
	type candidate struct {
		raw       string
		hasAlias  bool
		norm      string
		truncated bool
	}
	cands := make([]candidate, 0, len(members))
	anyNonTruncated := false
	for _, m := range members {
		_, alias, hasAlias := SplitGraphEntityName(m)
		if !hasAlias {
			return m
		}
		norm, trunc := NormalizeGraphAlias(alias)
		if !trunc {
			anyNonTruncated = true
		}
		cands = append(cands, candidate{raw: m, hasAlias: true, norm: norm, truncated: trunc})
	}
	pool := make([]candidate, 0, len(cands))
	for _, c := range cands {
		if anyNonTruncated && c.truncated {
			continue
		}
		pool = append(pool, c)
	}
	sort.Slice(pool, func(i, j int) bool {
		if len(pool[i].norm) != len(pool[j].norm) {
			return len(pool[i].norm) < len(pool[j].norm)
		}
		return pool[i].raw < pool[j].raw
	})
	return pool[0].raw
}

func computePlanDigest(plan GraphAliasPlan) string {
	payload := struct {
		Summary          GraphAliasPlanSummary       `json:"summary"`
		Merges           []GraphAliasMergeAction     `json:"merges"`
		ReviewGroups     []GraphAliasReviewGroup     `json:"reviewGroups"`
		ResolvedGroups   []GraphAliasResolvedGroup   `json:"resolvedGroups"`
		InvalidOverrides []GraphAliasInvalidOverride `json:"invalidOverrides"`
	}{
		Summary:          plan.Summary,
		Merges:           plan.Merges,
		ReviewGroups:     plan.ReviewGroups,
		ResolvedGroups:   plan.ResolvedGroups,
		InvalidOverrides: plan.InvalidOverrides,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func sortedDedup(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	sort.Strings(out)
	return out
}

func filterOutTarget(in []string, target string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != target {
			out = append(out, s)
		}
	}
	return out
}

func makeSet(in []string) map[string]bool {
	set := make(map[string]bool, len(in))
	for _, s := range in {
		set[s] = true
	}
	return set
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isStrictBetween(lower map[string]bool, mid []string, upper map[string]bool) bool {
	if len(mid) <= len(lower) || len(mid) >= len(upper) {
		return false
	}
	midSet := makeSet(mid)
	for k := range lower {
		if !midSet[k] {
			return false
		}
	}
	for k := range midSet {
		if !upper[k] {
			return false
		}
	}
	return true
}
