package lightrag

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

// GraphEntityNames returns all graph entity labels from GET /graph/label/list
// with strict contract validation (rejects JSON null and blank labels).
func (c *Client) GraphEntityNames(ctx context.Context) ([]string, error) {
	var labels []string
	if err := c.do(ctx, http.MethodGet, "/graph/label/list", nil, &labels); err != nil {
		return nil, err
	}
	if labels == nil {
		return nil, entity.ErrContract
	}
	out := make([]string, 0, len(labels))
	for _, raw := range labels {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, entity.ErrContract
		}
		out = append(out, name)
	}
	return out, nil
}

// GraphEntitySources fetches GET /graphs?label=...&max_depth=1&max_nodes=1 and
// returns the file_path of the exact matching node (properties.entity_id == name).
// Fails closed with entity.ErrNotFound when the exact node is absent.
func (c *Client) GraphEntitySources(ctx context.Context, name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", entity.ErrInvalidInput
	}
	params := url.Values{}
	params.Set("label", trimmed)
	params.Set("max_depth", "1")
	params.Set("max_nodes", "1")
	endpoint := fmt.Sprintf("/graphs?%s", params.Encode())

	var raw struct {
		Nodes []struct {
			Properties struct {
				EntityID string `json:"entity_id"`
				FilePath string `json:"file_path"`
			} `json:"properties"`
		} `json:"nodes"`
	}
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return "", err
	}
	for _, node := range raw.Nodes {
		if node.Properties.EntityID == trimmed {
			return strings.TrimSpace(node.Properties.FilePath), nil
		}
	}
	return "", entity.ErrNotFound
}

// PipelineBusy checks GET /documents/pipeline_status and returns true if any of
// busy, recovery_required, or destructive_busy is true. Missing required boolean
// fields fail closed with entity.ErrContract.
func (c *Client) PipelineBusy(ctx context.Context) (bool, error) {
	var status struct {
		Busy             *bool `json:"busy"`
		RecoveryRequired *bool `json:"recovery_required"`
		DestructiveBusy  *bool `json:"destructive_busy"`
	}
	if err := c.do(ctx, http.MethodGet, "/documents/pipeline_status", nil, &status); err != nil {
		return false, err
	}
	if status.Busy == nil || status.RecoveryRequired == nil || status.DestructiveBusy == nil {
		return false, entity.ErrContract
	}
	return *status.Busy || *status.RecoveryRequired || *status.DestructiveBusy, nil
}

// MergeGraphEntities invokes LightRAG 1.5.7 POST /graph/entities/merge to merge
// source entities into target. It validates the request client-side and requires
// HTTP 200 with {"status": "success", "data": {...}}.
func (c *Client) MergeGraphEntities(ctx context.Context, sources []string, target string) error {
	cleanTarget := strings.TrimSpace(target)
	if cleanTarget == "" || len(sources) == 0 {
		return entity.ErrInvalidInput
	}
	cleanSources := make([]string, 0, len(sources))
	for _, s := range sources {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || trimmed == cleanTarget {
			return entity.ErrInvalidInput
		}
		cleanSources = append(cleanSources, trimmed)
	}
	payload := map[string]any{
		"entities_to_change":    cleanSources,
		"entity_to_change_into": cleanTarget,
	}
	var resp struct {
		Status  string         `json:"status"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/graph/entities/merge", payload, &resp); err != nil {
		return err
	}
	if resp.Status != "success" || resp.Data == nil {
		return entity.ErrContract
	}
	return nil
}
