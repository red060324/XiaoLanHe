package lightrag

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

type lightragGraphNode struct {
	ID         string   `json:"id"`
	Labels     []string `json:"labels"`
	Properties struct {
		EntityID    string `json:"entity_id"`
		EntityType  string `json:"entity_type"`
		Description string `json:"description"`
	} `json:"properties"`
}

type lightragGraphEdge struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	Target     string `json:"target"`
	Properties struct {
		Weight      float64 `json:"weight"`
		Keywords    string  `json:"keywords"`
		Description string  `json:"description"`
	} `json:"properties"`
}

type lightragGraphResponse struct {
	Nodes       []lightragGraphNode `json:"nodes"`
	Edges       []lightragGraphEdge `json:"edges"`
	IsTruncated bool                `json:"is_truncated"`
}

func (c *Client) GraphLabels(ctx context.Context) ([]string, error) {
	var labels []string
	if err := c.do(ctx, http.MethodGet, "/graph/label/list", nil, &labels); err != nil {
		return nil, err
	}
	if labels == nil {
		return []string{}, nil
	}
	return labels, nil
}

func (c *Client) Graph(ctx context.Context, input entity.GraphInput) (entity.GraphSnapshot, error) {
	params := url.Values{}
	params.Set("label", input.Label)
	params.Set("max_depth", strconv.Itoa(input.MaxDepth))
	params.Set("max_nodes", strconv.Itoa(input.MaxNodes))
	endpoint := fmt.Sprintf("/graphs?%s", params.Encode())

	var raw lightragGraphResponse
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return entity.GraphSnapshot{}, err
	}

	nodes := make([]entity.GraphNode, 0, len(raw.Nodes))
	nodeExists := make(map[string]bool, len(raw.Nodes))
	for _, n := range raw.Nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			continue
		}
		label := strings.TrimSpace(n.Properties.EntityID)
		if label == "" && len(n.Labels) > 0 {
			label = strings.TrimSpace(n.Labels[0])
		}
		if label == "" {
			label = id
		}
		entityType := strings.TrimSpace(n.Properties.EntityType)
		if entityType == "" {
			entityType = "concept"
		}
		nodes = append(nodes, entity.GraphNode{
			ID:           id,
			Label:        label,
			EntityType:   entityType,
			Descriptions: splitGraphDescriptions(n.Properties.Description),
		})
		nodeExists[id] = true
	}

	edges := make([]entity.GraphEdge, 0, len(raw.Edges))
	for _, e := range raw.Edges {
		src := strings.TrimSpace(e.Source)
		tgt := strings.TrimSpace(e.Target)
		if src == "" || tgt == "" || !nodeExists[src] || !nodeExists[tgt] {
			continue
		}
		edges = append(edges, entity.GraphEdge{
			ID:          strings.TrimSpace(e.ID),
			Source:      src,
			Target:      tgt,
			Keywords:    strings.TrimSpace(e.Properties.Keywords),
			Description: strings.Join(splitGraphDescriptions(e.Properties.Description), " "),
			Weight:      e.Properties.Weight,
		})
	}

	return entity.GraphSnapshot{
		Label:       input.Label,
		Nodes:       nodes,
		Edges:       edges,
		IsTruncated: raw.IsTruncated,
	}, nil
}

func splitGraphDescriptions(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(raw, "<SEP>")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		clean := strings.TrimSpace(part)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}
