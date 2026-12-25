package lightrag

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type entityTypesPromptFile struct {
	Guidance     string   `yaml:"entity_types_guidance"`
	TextExamples []string `yaml:"entity_extraction_examples"`
	JSONExamples []string `yaml:"entity_extraction_json_examples"`
}

func TestEntityTypesPromptConfig(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "deploy", "lightrag", "entity_types_game.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	content := string(raw)

	// Whole-file zero full-width parentheses check (matches 100% half-width AGE graph nodes).
	if strings.ContainsAny(content, "（）") {
		t.Fatalf("entity_types_game.yaml must not contain full-width parentheses U+FF08/U+FF09")
	}

	var cfg entityTypesPromptFile
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("unmarshal YAML: %v", err)
	}
	if strings.TrimSpace(cfg.Guidance) == "" {
		t.Fatalf("entity_types_guidance must be non-empty")
	}

	// Verify all 11 canonical game entity types are defined.
	requiredTypes := []string{
		"- Content:", "- Creature:", "- Person:", "- Artifact:", "- Method:",
		"- Concept:", "- Location:", "- Event:", "- Organization:", "- Category:", "- Data:",
	}
	for _, typ := range requiredTypes {
		if !strings.Contains(cfg.Guidance, typ) {
			t.Fatalf("entity_types_guidance missing canonical type %q", typ)
		}
	}

	// Verify bilingual half-width naming rule & strict exclusions.
	requiredGuidanceTokens := []string{
		"STRICT EXCLUSIONS",
		"NAMING CONSISTENCY",
		"中文规范名(Official English)",
		"half-width parentheses",
		"CANONICAL RELATIONSHIP PREDICATES",
		"belongs_to_game",
		"located_in",
		"drops_item",
		"uses_skill",
		"counters",
		"synergizes_with",
		"mutually_exclusive_with",
		"belongs_to_class",
		"applies_status",
		"part_of_system",
	}
	for _, tok := range requiredGuidanceTokens {
		if !strings.Contains(cfg.Guidance, tok) {
			t.Fatalf("entity_types_guidance missing required section/token %q", tok)
		}
	}

	if len(cfg.TextExamples) < 2 {
		t.Fatalf("expected >=2 entity_extraction_examples, got %d", len(cfg.TextExamples))
	}
	for i, ex := range cfg.TextExamples {
		if !strings.Contains(ex, "{tuple_delimiter}") || !strings.Contains(ex, "{completion_delimiter}") {
			t.Fatalf("text example[%d] missing required LightRAG delimiters", i)
		}
		if strings.ContainsAny(ex, "（）") {
			t.Fatalf("text example[%d] contains full-width parentheses", i)
		}
	}

	if len(cfg.JSONExamples) < 2 {
		t.Fatalf("expected >=2 entity_extraction_json_examples, got %d", len(cfg.JSONExamples))
	}
	for i, ex := range cfg.JSONExamples {
		var parsed struct {
			Entities []struct {
				Name        string `json:"name"`
				Type        string `json:"type"`
				Description string `json:"description"`
			} `json:"entities"`
			Relationships []struct {
				Source      string `json:"source"`
				Target      string `json:"target"`
				Keywords    string `json:"keywords"`
				Description string `json:"description"`
			} `json:"relationships"`
		}
		if err := json.Unmarshal([]byte(ex), &parsed); err != nil {
			t.Fatalf("json example[%d] invalid JSON: %v", i, err)
		}
		if len(parsed.Entities) == 0 || len(parsed.Relationships) == 0 {
			t.Fatalf("json example[%d] must have non-empty entities and relationships", i)
		}
		for _, ent := range parsed.Entities {
			if strings.TrimSpace(ent.Name) == "" || strings.TrimSpace(ent.Type) == "" || strings.TrimSpace(ent.Description) == "" {
				t.Fatalf("json example[%d] has incomplete entity: %+v", i, ent)
			}
		}
		for _, rel := range parsed.Relationships {
			if strings.TrimSpace(rel.Source) == "" || strings.TrimSpace(rel.Target) == "" || strings.TrimSpace(rel.Keywords) == "" {
				t.Fatalf("json example[%d] has incomplete relationship: %+v", i, rel)
			}
		}
	}
}
