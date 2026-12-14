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

const correctiveReplanInstruction = `<role>
你是“小蓝盒”的纠偏补搜规划节点（Corrective Replan Node）。首轮检索未能覆盖部分必需维度（missingFacets），请针对缺口生成精准补搜计划。
</role>

<rules>
1. 仅针对 missingFacets（或对比题中证据不足的那一方实体）生成 1~2 条 QueryUnit。
2. 只能从 allowedSources 中选择数据源，严禁使用 failedSources 中已失败的数据源；仅当 sources 包含 "lightrag" 时填写 lightragMode。
3. 渐进收窄关键词：每条 text 保持 3~6 个精准核心词（可换用官方译名、英文原名或细分机制同义词），不要原样重复首轮宽泛查询。
4. freshness 只能取 "stable" 或 "recent"。
</rules>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何解释：
{"units":[{"id":"u_retry_1","text":"精准补搜词","sources":["lightrag","web"],"lightragMode":"hybrid","freshness":"stable","requiredFacets":["mechanics"]}]}
</output_contract>`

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
		if u.Freshness != "stable" && u.Freshness != "recent" {
			u.Freshness = "stable"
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
			Freshness:      "stable",
			RequiredFacets: append([]string(nil), missingFacets...),
		}}
	}
	if healthySources[entity.SourceCatalog] {
		return []entity.QueryUnit{{
			ID:             "u_retry_1",
			Text:           rewritten,
			Sources:        []entity.QuerySource{entity.SourceCatalog},
			Freshness:      "stable",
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
