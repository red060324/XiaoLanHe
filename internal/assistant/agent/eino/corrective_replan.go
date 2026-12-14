package eino

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

const correctiveReplanInstruction = `You are XiaoLanHe's Corrective Replan Node.
Some required facets were not covered in the first retrieval pass. Return exactly one strict JSON object:
{"units":[{"id":"u_retry_1","text":"...","sources":["catalog","lightrag"],"lightragMode":"hybrid","freshness":"evergreen","requiredFacets":["..."]}]}
Rules:
1. Return 1 to 2 QueryUnits targeting ONLY the missingFacets (or any under-covered entity in a comparison).
2. NEVER use any source listed in failedSources or absent from allowedSources.
3. Progressively narrow focus: keep each query short (3-6 core keywords), targeted at the specific missing facet or alternative synonyms, without repeating the initial broad query.
4. No markdown, no prose, no unknown fields.`

type CorrectiveReplanNode struct {
	model model.BaseChatModel
}

func NewCorrectiveReplanNode(chatModel model.BaseChatModel) *CorrectiveReplanNode {
	return &CorrectiveReplanNode{model: chatModel}
}

type correctiveReplanResponse struct {
	Units []entity.QueryUnit `json:"units"`
}

func (n *CorrectiveReplanNode) Replan(
	ctx context.Context,
	query string,
	missingFacets []string,
	failedSources map[entity.QuerySource]string,
	allowedSources map[entity.QuerySource]bool,
	allowedModes map[entity.LightRAGMode]bool,
	webEnabled bool,
	budget *assistant.Budget,
) (units []entity.QueryUnit, reason string, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.replan", attribute.Int("missing_facets", len(missingFacets)))
	defer func() {
		span.SetAttributes(
			attribute.Int("replan_units", len(units)),
			attribute.String("assistant.fallback_reason", reason),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()
	if len(missingFacets) == 0 {
		return nil, "no_missing_facets", nil
	}
	healthySources := filterHealthySources(allowedSources, failedSources, webEnabled)
	if len(healthySources) == 0 {
		return nil, "no_healthy_sources", nil
	}
	if err := budget.TakeModel(ctx); err != nil {
		return nil, "budget_exhausted", err
	}
	payload, _ := json.Marshal(map[string]any{
		"query":          strings.TrimSpace(query),
		"missingFacets":  missingFacets,
		"failedSources":  failedSources,
		"allowedSources": sourceList(healthySources),
		"allowedModes":   modeList(allowedModes),
	})
	resp, err := n.model.Generate(ctx, []*schema.Message{
		schema.SystemMessage(correctiveReplanInstruction),
		schema.UserMessage(string(payload)),
	})
	if err != nil {
		return fallbackCorrectiveUnits(query, missingFacets, healthySources, allowedModes), "model_error", nil
	}
	units, parseErr := parseCorrectiveUnits(resp.Content, healthySources, allowedModes)
	if parseErr != nil || len(units) == 0 {
		return fallbackCorrectiveUnits(query, missingFacets, healthySources, allowedModes), "invalid_json", nil
	}
	return units, "", nil
}

func filterHealthySources(allowed map[entity.QuerySource]bool, failed map[entity.QuerySource]string, webEnabled bool) map[entity.QuerySource]bool {
	out := make(map[entity.QuerySource]bool, len(allowed))
	for src, ok := range allowed {
		if !ok {
			continue
		}
		if src == entity.SourceWeb && !webEnabled {
			continue
		}
		if _, isFailed := failed[src]; isFailed {
			continue
		}
		out[src] = true
	}
	return out
}

func parseCorrectiveUnits(raw string, healthySources map[entity.QuerySource]bool, allowedModes map[entity.LightRAGMode]bool) ([]entity.QueryUnit, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
		trimmed = strings.TrimPrefix(trimmed, "```")
		trimmed = strings.TrimSuffix(trimmed, "```")
		trimmed = strings.TrimSpace(trimmed)
	}
	var parsed correctiveReplanResponse
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Units) == 0 {
		return nil, fmt.Errorf("empty corrective units")
	}
	if len(parsed.Units) > 2 {
		parsed.Units = parsed.Units[:2]
	}
	valid := make([]entity.QueryUnit, 0, len(parsed.Units))
	for idx, u := range parsed.Units {
		filteredSources := make([]entity.QuerySource, 0, len(u.Sources))
		hasLightRAG := false
		for _, src := range u.Sources {
			if healthySources[src] {
				filteredSources = append(filteredSources, src)
				if src == entity.SourceLightRAG {
					hasLightRAG = true
				}
			}
		}
		u.Sources = filteredSources
		u.Text = strings.TrimSpace(u.Text)
		if len(u.Sources) == 0 || u.Text == "" {
			continue
		}
		if u.ID == "" {
			u.ID = fmt.Sprintf("u_retry_%d", idx+1)
		}
		if u.Freshness == "" {
			u.Freshness = "evergreen"
		}
		if hasLightRAG {
			if u.LightRAGMode == "" || !allowedModes[u.LightRAGMode] {
				u.LightRAGMode = defaultLightRAGMode(allowedModes)
			}
		} else {
			u.LightRAGMode = ""
		}
		valid = append(valid, u)
	}
	if len(valid) == 0 {
		return nil, fmt.Errorf("no healthy corrective units")
	}
	return valid, nil
}

func fallbackCorrectiveUnits(query string, missingFacets []string, healthySources map[entity.QuerySource]bool, allowedModes map[entity.LightRAGMode]bool) []entity.QueryUnit {
	rewritten := strings.TrimSpace(query + " " + strings.Join(missingFacets, " "))
	if rewritten == "" {
		return nil
	}
	if healthySources[entity.SourceLightRAG] {
		return []entity.QueryUnit{{
			ID:             "u_retry_1",
			Text:           rewritten,
			Sources:        []entity.QuerySource{entity.SourceLightRAG},
			LightRAGMode:   defaultLightRAGMode(allowedModes),
			Freshness:      "evergreen",
			RequiredFacets: append([]string(nil), missingFacets...),
		}}
	}
	if healthySources[entity.SourceCatalog] {
		return []entity.QueryUnit{{
			ID:             "u_retry_1",
			Text:           rewritten,
			Sources:        []entity.QuerySource{entity.SourceCatalog},
			Freshness:      "evergreen",
			RequiredFacets: append([]string(nil), missingFacets...),
		}}
	}
	if healthySources[entity.SourceWeb] {
		return []entity.QueryUnit{{
			ID:             "u_retry_1",
			Text:           rewritten,
			Sources:        []entity.QuerySource{entity.SourceWeb},
			Freshness:      "recent",
			RequiredFacets: append([]string(nil), missingFacets...),
		}}
	}
	return nil
}

func defaultLightRAGMode(allowedModes map[entity.LightRAGMode]bool) entity.LightRAGMode {
	for _, m := range []entity.LightRAGMode{entity.LightRAGHybrid, entity.LightRAGMix, entity.LightRAGLocal, entity.LightRAGGlobal} {
		if allowedModes[m] {
			return m
		}
	}
	return entity.LightRAGHybrid
}
