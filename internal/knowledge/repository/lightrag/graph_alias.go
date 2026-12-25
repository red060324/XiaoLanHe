package lightrag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

const maxHealthSnapshotBytes = 8 << 20 // 8 MiB dedicated cap for read-only health snapshots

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

// GraphEntityType fetches GET /graphs?label=...&max_depth=1&max_nodes=1 and
// returns the exact matching node's entity_type, normalizing blank values to
// "UNKNOWN" (never masking them as "concept").
func (c *Client) GraphEntityType(ctx context.Context, name string) (string, error) {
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
				EntityID   string `json:"entity_id"`
				EntityType string `json:"entity_type"`
			} `json:"properties"`
		} `json:"nodes"`
	}
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return "", err
	}
	for _, node := range raw.Nodes {
		if node.Properties.EntityID == trimmed {
			return entity.NormalizeGraphEntityType(node.Properties.EntityType), nil
		}
	}
	return "", entity.ErrNotFound
}

// GraphTypeSnapshot fetches a read-only snapshot of node entity types via
// GET /graphs?label=*&max_depth=1&max_nodes=N using a dedicated 8 MiB bounded
// reader that ignores edges/descriptions and steps down (1000 -> 500 -> 200)
// if a response exceeds the byte cap, always reporting truncation honestly.
func (c *Client) GraphTypeSnapshot(ctx context.Context, maxNodes int) ([]entity.GraphEntityTypeSample, bool, error) {
	if maxNodes <= 0 {
		maxNodes = 1000
	}
	ladder := []int{maxNodes}
	for _, step := range []int{500, 200} {
		if step < maxNodes {
			ladder = append(ladder, step)
		}
	}

	var lastErr error
	for idx, limit := range ladder {
		samples, truncated, oversized, err := c.fetchTypeSnapshotOnce(ctx, limit)
		if err == nil {
			if idx > 0 {
				truncated = true
			}
			return samples, truncated, nil
		}
		lastErr = err
		if !oversized || idx+1 >= len(ladder) {
			break
		}
	}
	return nil, false, lastErr
}

func (c *Client) fetchTypeSnapshotOnce(ctx context.Context, maxNodes int) ([]entity.GraphEntityTypeSample, bool, bool, error) {
	params := url.Values{}
	params.Set("label", "*")
	params.Set("max_depth", "1")
	params.Set("max_nodes", strconv.Itoa(maxNodes))
	endpoint := fmt.Sprintf("/graphs?%s", params.Encode())

	reqCtx := ctx
	var cancel context.CancelFunc
	if c.readTimeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, c.readTimeout)
		defer cancel()
	}
	request, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.baseURL+endpoint, nil)
	if err != nil {
		return nil, false, false, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-API-Key", c.apiKey)
	request.Header.Set("LIGHTRAG-WORKSPACE", c.workspace)

	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, false, ctx.Err()
		}
		if reqCtx.Err() != nil {
			return nil, false, false, reqCtx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, false, false, context.DeadlineExceeded
		}
		return nil, false, false, entity.ErrUnavailable
	}
	defer response.Body.Close()

	limited := io.LimitReader(response.Body, maxHealthSnapshotBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, false, false, entity.ErrUnavailable
	}
	if len(data) > maxHealthSnapshotBytes {
		return nil, false, true, entity.ErrContract
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, false, false, mapStatus(response.StatusCode)
	}

	var raw struct {
		IsTruncated bool `json:"is_truncated"`
		Nodes       []struct {
			ID         string `json:"id"`
			Properties struct {
				EntityID   string `json:"entity_id"`
				EntityType string `json:"entity_type"`
			} `json:"properties"`
		} `json:"nodes"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&raw); err != nil {
		return nil, false, false, entity.ErrContract
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, false, false, entity.ErrContract
	}

	samples := make([]entity.GraphEntityTypeSample, 0, len(raw.Nodes))
	for _, n := range raw.Nodes {
		name := strings.TrimSpace(n.Properties.EntityID)
		if name == "" {
			name = strings.TrimSpace(n.ID)
		}
		if name == "" {
			continue
		}
		samples = append(samples, entity.GraphEntityTypeSample{
			Name:       name,
			EntityType: entity.NormalizeGraphEntityType(n.Properties.EntityType),
		})
	}
	return samples, raw.IsTruncated, false, nil
}
