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
	"unicode"
)

const (
	GraphAliasCategorySingleAlias     = "compatible_single_alias"
	GraphAliasCategoryMultiAlias      = "compatible_multi_alias"
	GraphAliasCategoryCrossLangMirror = "cross_lang_mirror"
	GraphAliasCategoryOverride        = "override_merge"
	GraphAliasCategoryBrand           = "brand_alias"

	GraphAliasOverrideKindSameBase        = "same_base"
	GraphAliasOverrideKindCrossLangMirror = "cross_lang_mirror"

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
	Kind   string                `json:"kind,omitempty"`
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
	TotalEntities             int `json:"totalEntities"`
	CandidateEntities         int `json:"candidateEntities"`
	MergeGroupCount           int `json:"mergeGroupCount"`
	MergeSourceCount          int `json:"mergeSourceCount"`
	SingleAliasGroupCount     int `json:"singleAliasGroupCount"`
	CrossLangMirrorGroupCount int `json:"crossLangMirrorGroupCount"`
	ReviewGroupCount          int `json:"reviewGroupCount"`
	ResolvedSeparateCount     int `json:"resolvedSeparateCount"`
	AlreadySatisfiedCount     int `json:"alreadySatisfiedCount"`
	InvalidOverrideCount      int `json:"invalidOverrideCount"`
}

type GraphAliasPlan struct {
	PlanDigest       string                      `json:"planDigest"`
	Summary          GraphAliasPlanSummary       `json:"summary"`
	Merges           []GraphAliasMergeAction     `json:"merges"`
	ReviewGroups     []GraphAliasReviewGroup     `json:"reviewGroups"`
	ResolvedGroups   []GraphAliasResolvedGroup   `json:"resolvedGroups"`
	InvalidOverrides []GraphAliasInvalidOverride `json:"invalidOverrides"`
}

type bilingualKind string

const (
	bilingualKindOther       bilingualKind = "other"
	bilingualKindBilingual   bilingualKind = "bilingual"
	bilingualKindReversed    bilingualKind = "reversed"
	bilingualKindBareEnglish bilingualKind = "bare_english"
)

type bilingualClassification struct {
	kind      bilingualKind
	cnBase    string
	rawEng    string
	normEng   string
	truncated bool
}

// ClassifyBilingualEntityName classifies an entity name into "bilingual"
// (Han-containing base + English alias), "reversed" (English base +
// Han-containing alias), "bare_english" (ASCII English without Han), or "other".
func ClassifyBilingualEntityName(name string) (kind, cnBase, normEng string, truncated bool) {
	cl := classifyBilingualEntity(name)
	return string(cl.kind), cl.cnBase, cl.normEng, cl.truncated
}

func classifyBilingualEntity(name string) bilingualClassification {
	base, alias, hasAlias := SplitGraphEntityName(name)
	if base == "" {
		return bilingualClassification{kind: bilingualKindOther}
	}
	if hasAlias {
		if containsHan(base) && isEnglishPhrase(alias) {
			norm, trunc := NormalizeGraphAlias(alias)
			if norm != "" {
				return bilingualClassification{
					kind:      bilingualKindBilingual,
					cnBase:    base,
					rawEng:    alias,
					normEng:   norm,
					truncated: trunc,
				}
			}
		} else if isEnglishPhrase(base) && containsHan(alias) {
			norm, trunc := NormalizeGraphAlias(base)
			if norm != "" {
				return bilingualClassification{
					kind:      bilingualKindReversed,
					cnBase:    alias,
					rawEng:    base,
					normEng:   norm,
					truncated: trunc,
				}
			}
		}
		return bilingualClassification{kind: bilingualKindOther}
	}
	if isEnglishPhrase(base) {
		norm, trunc := NormalizeGraphAlias(base)
		if norm != "" {
			return bilingualClassification{
				kind:      bilingualKindBareEnglish,
				rawEng:    base,
				normEng:   norm,
				truncated: trunc,
			}
		}
	}
	return bilingualClassification{kind: bilingualKindOther}
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func isEnglishPhrase(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || containsHan(trimmed) {
		return false
	}
	hasLetter := false
	for _, r := range trimmed {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			hasLetter = true
			continue
		}
		if (r >= 0x20 && r <= 0x7E) || r == '’' || r == '…' {
			continue
		}
		return false
	}
	return hasLetter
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
	s = strings.Join(strings.Fields(s), " ")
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
//  1. Entities sharing a base name with at least one other entity
//  2. Brand-misnamed entities (base "小蓝盒" / "XiaoLanHe")
//  3. Entities whose normalized alias matches a brand-misnamed entity's alias
//  4. Entities named in loaded overrides (to verify already_satisfied single targets)
//  5. Cross-language mirror candidates (normalized English key has both bilingual
//     and bare_english/reversed members)
func GraphAliasCandidateNames(allNames []string, overrides *GraphAliasOverrideFile) []string {
	baseCount := make(map[string]int, len(allNames))
	brandAliases := make(map[string]bool)
	uniqueNames := make(map[string]bool, len(allNames))
	type engBucket struct {
		hasBilingual bool
		hasPeer      bool
		names        []string
	}
	engBuckets := make(map[string]*engBucket)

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
			cl := classifyBilingualEntity(name)
			if cl.kind != bilingualKindOther && cl.normEng != "" {
				b := engBuckets[cl.normEng]
				if b == nil {
					b = &engBucket{}
					engBuckets[cl.normEng] = b
				}
				b.names = append(b.names, name)
				if cl.kind == bilingualKindBilingual {
					b.hasBilingual = true
				} else {
					b.hasPeer = true
				}
			}
		}
	}

	mirrorCandidateNames := make(map[string]bool)
	for _, b := range engBuckets {
		if b.hasBilingual && b.hasPeer {
			for _, n := range b.names {
				mirrorCandidateNames[n] = true
			}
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
		if IsBrandEntityBase(base) || baseCount[base] > 1 || overrideNames[name] || mirrorCandidateNames[name] {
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

type gameEngKey struct {
	game string
	eng  string
}

type gameEntityKey struct {
	game string
	name string
}

type validatedOverride struct {
	kind      string // same_base | cross_lang_mirror
	baseKey   gameBaseKey
	engKey    gameEngKey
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

	// Validate overrides up front across dual keyspaces: same_base and cross_lang_mirror.
	validSameBaseOverrides := make(map[gameBaseKey]*validatedOverride)
	invalidSameBaseReasons := make(map[gameBaseKey]string)
	validMirrorOverrides := make(map[gameEngKey]*validatedOverride)
	invalidMirrorReasons := make(map[gameEngKey]string)

	if overrides != nil {
		if overrides.Version != 1 {
			plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
				Reason: fmt.Sprintf("invalid_version:%d", overrides.Version),
			})
		} else {
			seenSameBaseKeys := make(map[gameBaseKey]bool)
			seenMirrorKeys := make(map[gameEngKey]bool)
			allValid := make([]*validatedOverride, 0, len(overrides.Groups))

			for _, grp := range overrides.Groups {
				vo, invReason, label := validateOverrideGroup(grp)
				if invReason != "" {
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   strings.TrimSpace(grp.Game),
						Base:   label,
						Names:  sortedDedup(grp.Names),
						Reason: invReason,
					})
					kind := strings.ToLower(strings.TrimSpace(grp.Kind))
					game := strings.ToLower(strings.TrimSpace(grp.Game))
					if game != "" && label != "" {
						if kind == GraphAliasOverrideKindCrossLangMirror {
							invalidMirrorReasons[gameEngKey{game: game, eng: label}] = invReason
						} else if kind == "" || kind == GraphAliasOverrideKindSameBase {
							invalidSameBaseReasons[gameBaseKey{game: game, base: label}] = invReason
						}
					}
					continue
				}
				if vo.kind == GraphAliasOverrideKindCrossLangMirror {
					if seenMirrorKeys[vo.engKey] {
						plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
							Game:   vo.engKey.game,
							Base:   vo.engKey.eng,
							Names:  vo.names,
							Reason: "duplicate_group",
						})
						delete(validMirrorOverrides, vo.engKey)
						invalidMirrorReasons[vo.engKey] = "duplicate_group"
						continue
					}
					seenMirrorKeys[vo.engKey] = true
					validMirrorOverrides[vo.engKey] = vo
					allValid = append(allValid, vo)
				} else {
					if seenSameBaseKeys[vo.baseKey] {
						plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
							Game:   vo.baseKey.game,
							Base:   vo.baseKey.base,
							Names:  vo.names,
							Reason: "duplicate_group",
						})
						delete(validSameBaseOverrides, vo.baseKey)
						invalidSameBaseReasons[vo.baseKey] = "duplicate_group"
						continue
					}
					seenSameBaseKeys[vo.baseKey] = true
					validSameBaseOverrides[vo.baseKey] = vo
					allValid = append(allValid, vo)
				}
			}

			// Detect cross-group entity overlap across same_base and cross_lang_mirror overrides.
			entityOwners := make(map[gameEntityKey][]*validatedOverride)
			for _, vo := range allValid {
				if vo.kind == GraphAliasOverrideKindCrossLangMirror {
					if validMirrorOverrides[vo.engKey] != vo {
						continue
					}
				} else {
					if validSameBaseOverrides[vo.baseKey] != vo {
						continue
					}
				}
				game := vo.baseKey.game
				if vo.kind == GraphAliasOverrideKindCrossLangMirror {
					game = vo.engKey.game
				}
				for _, n := range vo.names {
					ek := gameEntityKey{game: game, name: n}
					entityOwners[ek] = append(entityOwners[ek], vo)
				}
			}
			overlapped := make(map[*validatedOverride]bool)
			for _, owners := range entityOwners {
				if len(owners) > 1 {
					for _, vo := range owners {
						overlapped[vo] = true
					}
				}
			}
			for _, vo := range allValid {
				if !overlapped[vo] {
					continue
				}
				if vo.kind == GraphAliasOverrideKindCrossLangMirror {
					delete(validMirrorOverrides, vo.engKey)
					invalidMirrorReasons[vo.engKey] = "overlapping_override_entity"
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   vo.engKey.game,
						Base:   vo.engKey.eng,
						Names:  vo.names,
						Reason: "overlapping_override_entity",
					})
				} else {
					delete(validSameBaseOverrides, vo.baseKey)
					invalidSameBaseReasons[vo.baseKey] = "overlapping_override_entity"
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   vo.baseKey.game,
						Base:   vo.baseKey.base,
						Names:  vo.names,
						Reason: "overlapping_override_entity",
					})
				}
			}
		}
	}

	// Track per-game entity resolution state across Stage A (same_base),
	// Stage B (cross_lang_mirror), and Stage C (brand).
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

	// Map (game, target) -> index in plan.Merges so multi-stage actions coalesce cleanly
	// and preserve the invariant Targets ∩ Sources == ∅.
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
		// If any source was previously a target in plan.Merges, fold its sources
		// directly into action.Target and invalidate the superseded merge action
		// so Targets ∩ Sources == ∅ always holds.
		expanded := make([]string, 0, len(action.Sources))
		for _, src := range action.Sources {
			expanded = append(expanded, src)
			srcKey := mergeTargetKey{game: action.Game, target: src}
			if oldIdx, wasTarget := mergeIdxByTarget[srcKey]; wasTarget {
				expanded = append(expanded, plan.Merges[oldIdx].Sources...)
				plan.Merges[oldIdx].Sources = nil
				delete(mergeIdxByTarget, srcKey)
			}
		}
		action.Sources = filterOutTarget(sortedDedup(expanded), action.Target)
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
	retargetResolutions := func(game string, mergedSources []string, newTarget string) {
		srcSet := makeSet(mergedSources)
		for name, res := range resolutions[game] {
			if srcSet[name] || (res.status == "merged" && srcSet[res.target]) {
				setRes(game, name, "merged", newTarget)
			}
		}
		setRes(game, newTarget, "resolved", newTarget)
	}

	// === Stage A: Same-base grouping ===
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
		if invReason, hasInv := invalidSameBaseReasons[key]; hasInv {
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

		if ov, hasOv := validSameBaseOverrides[key]; hasOv {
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

		// Automatic compatibility check & bilingual-first canonical target selection.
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

	// Check unmatched valid same_base overrides.
	unmatchedBaseKeys := make([]gameBaseKey, 0)
	for k, ov := range validSameBaseOverrides {
		if !ov.matched {
			unmatchedBaseKeys = append(unmatchedBaseKeys, k)
		}
	}
	sort.Slice(unmatchedBaseKeys, func(i, j int) bool {
		if unmatchedBaseKeys[i].game != unmatchedBaseKeys[j].game {
			return unmatchedBaseKeys[i].game < unmatchedBaseKeys[j].game
		}
		return unmatchedBaseKeys[i].base < unmatchedBaseKeys[j].base
	})
	for _, k := range unmatchedBaseKeys {
		ov := validSameBaseOverrides[k]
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

	// === Stage B: Cross-language mirror grouping ===
	mirrorByKey := make(map[gameEngKey][]string)
	for game, names := range nonBrandByGame {
		for _, name := range names {
			cl := classifyBilingualEntity(name)
			if cl.kind == bilingualKindOther || cl.normEng == "" {
				continue
			}
			mk := gameEngKey{game: game, eng: cl.normEng}
			mirrorByKey[mk] = append(mirrorByKey[mk], name)
		}
	}

	mirrorKeys := make([]gameEngKey, 0, len(mirrorByKey))
	for mk := range mirrorByKey {
		mirrorKeys = append(mirrorKeys, mk)
	}
	sort.Slice(mirrorKeys, func(i, j int) bool {
		if mirrorKeys[i].game != mirrorKeys[j].game {
			return mirrorKeys[i].game < mirrorKeys[j].game
		}
		return mirrorKeys[i].eng < mirrorKeys[j].eng
	})

	for _, mk := range mirrorKeys {
		members := sortedDedup(mirrorByKey[mk])

		if invReason, hasInv := invalidMirrorReasons[mk]; hasInv {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   mk.game,
				Base:   mk.eng,
				Names:  members,
				Reason: "invalid_override:" + invReason,
			})
			for _, m := range members {
				setRes(mk.game, m, "review", "")
			}
			continue
		}

		// Cross-language mirror overrides take precedence.
		if ov, hasOv := validMirrorOverrides[mk]; hasOv {
			if len(members) == 1 && len(ov.merges) > 0 && len(ov.surviving) == 1 && members[0] == ov.surviving[0] {
				ov.matched = true
				plan.ResolvedGroups = append(plan.ResolvedGroups, GraphAliasResolvedGroup{
					Game:   mk.game,
					Base:   mk.eng,
					Names:  members,
					Status: GraphAliasStatusAlreadySatisfied,
					Reason: ov.reason,
				})
				setRes(mk.game, members[0], "resolved", members[0])
				continue
			}
			if len(members) < 2 {
				continue
			}
			ov.matched = true
			// Check if any member is already blocked in Stage A review.
			blockedInReview := false
			for _, m := range members {
				if res, ok := resolutions[mk.game][m]; ok && res.status == "review" {
					blockedInReview = true
					break
				}
			}
			if blockedInReview {
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   mk.game,
					Base:   mk.eng,
					Names:  members,
					Reason: "mirror_target_in_review",
				})
				for _, m := range members {
					setRes(mk.game, m, "review", "")
				}
				continue
			}
			switch {
			case stringSlicesEqual(members, ov.names):
				if len(ov.merges) == 0 {
					plan.ResolvedGroups = append(plan.ResolvedGroups, GraphAliasResolvedGroup{
						Game:   mk.game,
						Base:   mk.eng,
						Names:  members,
						Status: GraphAliasStatusKeepSeparate,
						Reason: ov.reason,
					})
					for _, m := range members {
						setRes(mk.game, m, "resolved", m)
					}
				} else {
					for _, ms := range ov.merges {
						addOrCoalesceMerge(GraphAliasMergeAction{
							Game:     mk.game,
							Base:     mk.eng,
							Target:   ms.Target,
							Sources:  ms.Sources,
							Category: GraphAliasCategoryOverride,
							Reason:   ov.reason,
						})
						retargetResolutions(mk.game, ms.Sources, ms.Target)
					}
				}
			case len(ov.merges) > 0 && len(ov.surviving) >= 2 && stringSlicesEqual(members, ov.surviving):
				plan.ResolvedGroups = append(plan.ResolvedGroups, GraphAliasResolvedGroup{
					Game:   mk.game,
					Base:   mk.eng,
					Names:  members,
					Status: GraphAliasStatusAlreadySatisfiedSplit,
					Reason: ov.reason,
				})
				for _, m := range members {
					setRes(mk.game, m, "resolved", m)
				}
			case len(ov.merges) > 0 && isStrictBetween(ov.survSet, members, ov.nameSet):
				memberSet := makeSet(members)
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
						Game:     mk.game,
						Base:     mk.eng,
						Target:   ms.Target,
						Sources:  remSources,
						Category: GraphAliasCategoryOverride,
						Reason:   ov.reason,
					})
					retargetResolutions(mk.game, remSources, ms.Target)
					emitted++
				}
				if emitted == 0 {
					plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
						Game:   mk.game,
						Base:   mk.eng,
						Names:  ov.names,
						Reason: "member_mismatch",
					})
					plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
						Game:   mk.game,
						Base:   mk.eng,
						Names:  members,
						Reason: "invalid_override:member_mismatch",
					})
					for _, m := range members {
						setRes(mk.game, m, "review", "")
					}
				}
			default:
				plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
					Game:   mk.game,
					Base:   mk.eng,
					Names:  ov.names,
					Reason: "member_mismatch",
				})
				plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
					Game:   mk.game,
					Base:   mk.eng,
					Names:  members,
					Reason: "invalid_override:member_mismatch",
				})
				for _, m := range members {
					setRes(mk.game, m, "review", "")
				}
			}
			continue
		}

		// Automatic cross-language mirror detection requires at least 1 bilingual
		// member and at least 1 mirror peer (bare_english or reversed).
		hasBilingual := false
		hasPeer := false
		hasTruncated := false
		for _, m := range members {
			cl := classifyBilingualEntity(m)
			if cl.truncated {
				hasTruncated = true
			}
			if cl.kind == bilingualKindBilingual {
				hasBilingual = true
			} else if cl.kind == bilingualKindBareEnglish || cl.kind == bilingualKindReversed {
				hasPeer = true
			}
		}
		if !hasBilingual || !hasPeer {
			continue
		}

		if hasTruncated {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   mk.game,
				Base:   mk.eng,
				Names:  members,
				Reason: "mirror_truncated_alias",
			})
			for _, m := range members {
				setRes(mk.game, m, "review", "")
			}
			continue
		}

		// Inspect Stage A resolutions for all members.
		inReview := false
		overriddenNonBilingual := false
		bilingualTargetSet := make(map[string]bool)
		var peerMembers []string

		for _, m := range members {
			cl := classifyBilingualEntity(m)
			res, hasRes := resolutions[mk.game][m]
			if hasRes && res.status == "review" {
				inReview = true
				break
			}
			rep := m
			if hasRes && res.target != "" {
				rep = res.target
			}
			if cl.kind == bilingualKindBilingual {
				repCl := classifyBilingualEntity(rep)
				if repCl.kind != bilingualKindBilingual || repCl.truncated {
					overriddenNonBilingual = true
					break
				}
				bilingualTargetSet[rep] = true
			} else {
				peerMembers = append(peerMembers, m)
			}
		}

		if inReview {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   mk.game,
				Base:   mk.eng,
				Names:  members,
				Reason: "mirror_target_in_review",
			})
			for _, m := range members {
				setRes(mk.game, m, "review", "")
			}
			continue
		}
		if overriddenNonBilingual {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   mk.game,
				Base:   mk.eng,
				Names:  members,
				Reason: "mirror_target_overridden_non_bilingual",
			})
			for _, m := range members {
				setRes(mk.game, m, "review", "")
			}
			continue
		}
		if len(bilingualTargetSet) != 1 {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   mk.game,
				Base:   mk.eng,
				Names:  members,
				Reason: "mirror_ambiguous_chinese",
			})
			for _, m := range members {
				setRes(mk.game, m, "review", "")
			}
			continue
		}

		var finalTarget string
		for t := range bilingualTargetSet {
			finalTarget = t
		}
		tgtCl := classifyBilingualEntity(finalTarget)

		// Verify reversed Chinese match and short-English guard on every peer.
		guardFailReason := ""
		for _, peer := range peerMembers {
			pCl := classifyBilingualEntity(peer)
			if pCl.kind == bilingualKindReversed {
				if pCl.cnBase != tgtCl.cnBase {
					guardFailReason = "mirror_ambiguous_chinese"
					break
				}
			} else if pCl.kind == bilingualKindBareEnglish {
				if len(pCl.normEng) < 2 {
					guardFailReason = "mirror_short_english_key"
					break
				}
				if len(pCl.normEng) == 2 && pCl.rawEng != tgtCl.rawEng {
					guardFailReason = "mirror_short_english_key"
					break
				}
			}
		}
		if guardFailReason != "" {
			plan.ReviewGroups = append(plan.ReviewGroups, GraphAliasReviewGroup{
				Game:   mk.game,
				Base:   mk.eng,
				Names:  members,
				Reason: guardFailReason,
			})
			for _, m := range members {
				setRes(mk.game, m, "review", "")
			}
			continue
		}

		addOrCoalesceMerge(GraphAliasMergeAction{
			Game:     mk.game,
			Base:     tgtCl.cnBase,
			Target:   finalTarget,
			Sources:  peerMembers,
			Category: GraphAliasCategoryCrossLangMirror,
			Reason:   "cross_language_mirror",
		})
		retargetResolutions(mk.game, peerMembers, finalTarget)
	}

	// Check unmatched valid cross_lang_mirror overrides.
	unmatchedMirrorKeys := make([]gameEngKey, 0)
	for mk, ov := range validMirrorOverrides {
		if !ov.matched {
			unmatchedMirrorKeys = append(unmatchedMirrorKeys, mk)
		}
	}
	sort.Slice(unmatchedMirrorKeys, func(i, j int) bool {
		if unmatchedMirrorKeys[i].game != unmatchedMirrorKeys[j].game {
			return unmatchedMirrorKeys[i].game < unmatchedMirrorKeys[j].game
		}
		return unmatchedMirrorKeys[i].eng < unmatchedMirrorKeys[j].eng
	})
	for _, mk := range unmatchedMirrorKeys {
		ov := validMirrorOverrides[mk]
		plan.InvalidOverrides = append(plan.InvalidOverrides, GraphAliasInvalidOverride{
			Game:   mk.game,
			Base:   mk.eng,
			Names:  ov.names,
			Reason: "group_not_found",
		})
	}

	// === Stage C: Brand-name resolution (reads updated Stage A+B resolutions) ===
	brandGames := make([]string, 0, len(brandByGame))
	for g := range brandByGame {
		brandGames = append(brandGames, g)
	}
	sort.Strings(brandGames)
	for _, game := range brandGames {
		brands := sortedDedup(brandByGame[game])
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

	// Compact out any superseded merge actions whose sources were folded into a later target.
	compactedMerges := make([]GraphAliasMergeAction, 0, len(plan.Merges))
	for _, m := range plan.Merges {
		if len(m.Sources) > 0 {
			compactedMerges = append(compactedMerges, m)
		}
	}
	plan.Merges = compactedMerges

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
		if m.Category == GraphAliasCategoryCrossLangMirror {
			summary.CrossLangMirrorGroupCount++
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

func validateOverrideGroup(grp GraphAliasOverrideGroup) (*validatedOverride, string, string) {
	game := strings.ToLower(strings.TrimSpace(grp.Game))
	kind := strings.ToLower(strings.TrimSpace(grp.Kind))
	if kind == "" {
		kind = GraphAliasOverrideKindSameBase
	}
	if kind != GraphAliasOverrideKindSameBase && kind != GraphAliasOverrideKindCrossLangMirror {
		return nil, "invalid_kind", kind
	}

	names := sortedDedup(grp.Names)
	var baseKey gameBaseKey
	var engKey gameEngKey
	var label string

	if kind == GraphAliasOverrideKindCrossLangMirror {
		var eng string
		for _, n := range names {
			b, _, _ := SplitGraphEntityName(n)
			if IsBrandEntityBase(b) {
				return nil, "brand_base_not_allowed", eng
			}
			cl := classifyBilingualEntity(n)
			if cl.kind == bilingualKindOther || cl.normEng == "" {
				return nil, "invalid_mirror_member", eng
			}
			if cl.truncated {
				return nil, "truncated_mirror_member", eng
			}
			if eng == "" {
				eng = cl.normEng
			} else if cl.normEng != eng {
				return nil, "mixed_english_keys", eng
			}
		}
		engKey = gameEngKey{game: game, eng: eng}
		label = eng
	} else {
		var base string
		for _, n := range names {
			b, _, _ := SplitGraphEntityName(n)
			if base == "" {
				base = b
			} else if b != base {
				return nil, "mixed_bases", base
			}
		}
		baseKey = gameBaseKey{game: game, base: base}
		label = base
		if IsBrandEntityBase(base) {
			return nil, "brand_base_not_allowed", label
		}
	}

	if game == "" {
		return nil, "empty_game", label
	}
	if len(names) < 2 {
		return nil, "too_few_names", label
	}
	nameSet := makeSet(names)
	seenTargets := make(map[string]bool)
	seenSources := make(map[string]bool)
	cleanMerges := make([]GraphAliasMergeSpec, 0, len(grp.Merges))
	for _, ms := range grp.Merges {
		target := strings.TrimSpace(ms.Target)
		if target == "" {
			return nil, "empty_target", label
		}
		if !nameSet[target] {
			return nil, "target_not_in_names", label
		}
		if seenTargets[target] {
			return nil, "duplicate_target", label
		}
		seenTargets[target] = true

		sources := sortedDedup(ms.Sources)
		if len(sources) == 0 {
			return nil, "empty_sources", label
		}
		for _, s := range sources {
			if !nameSet[s] {
				return nil, "source_not_in_names", label
			}
			if s == target {
				return nil, "target_in_sources", label
			}
			if seenSources[s] {
				return nil, "overlapping_sources", label
			}
			seenSources[s] = true
		}
		cleanMerges = append(cleanMerges, GraphAliasMergeSpec{Target: target, Sources: sources})
	}
	for t := range seenTargets {
		if seenSources[t] {
			return nil, "target_in_sources", label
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
		kind:      kind,
		baseKey:   baseKey,
		engKey:    engKey,
		names:     names,
		nameSet:   nameSet,
		merges:    cleanMerges,
		surviving: surviving,
		survSet:   makeSet(surviving),
		reason:    strings.TrimSpace(grp.Reason),
	}, "", label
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

// pickCanonicalTarget implements bilingual-first three-tier deterministic
// priority so English remains searchable in GraphLabels:
// 1. Shortest normalized non-truncated valid alias (tiebreak raw lex)
// 2. Bare name (when all aliases are truncated or invalid)
// 3. Shortest normalized truncated alias (tiebreak raw lex)
func pickCanonicalTarget(members []string) string {
	type candidate struct {
		raw       string
		hasAlias  bool
		norm      string
		truncated bool
	}
	var validBilingual []candidate
	var bare []string
	var truncated []candidate

	for _, m := range members {
		_, alias, hasAlias := SplitGraphEntityName(m)
		if !hasAlias {
			bare = append(bare, m)
			continue
		}
		norm, trunc := NormalizeGraphAlias(alias)
		if norm != "" && !trunc {
			validBilingual = append(validBilingual, candidate{raw: m, hasAlias: true, norm: norm, truncated: false})
		} else {
			truncated = append(truncated, candidate{raw: m, hasAlias: true, norm: norm, truncated: true})
		}
	}
	if len(validBilingual) > 0 {
		sort.Slice(validBilingual, func(i, j int) bool {
			if len(validBilingual[i].norm) != len(validBilingual[j].norm) {
				return len(validBilingual[i].norm) < len(validBilingual[j].norm)
			}
			return validBilingual[i].raw < validBilingual[j].raw
		})
		return validBilingual[0].raw
	}
	if len(bare) > 0 {
		sort.Strings(bare)
		return bare[0]
	}
	sort.Slice(truncated, func(i, j int) bool {
		if len(truncated[i].norm) != len(truncated[j].norm) {
			return len(truncated[i].norm) < len(truncated[j].norm)
		}
		return truncated[i].raw < truncated[j].raw
	})
	return truncated[0].raw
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
