package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestObservabilityConfigsAndECS2GResourceBounds(t *testing.T) {
	// 1. otelcol-config.yaml must target :8088 (zero :8080 drift)
	otelRaw, err := os.ReadFile("observability/otelcol-config.yaml")
	if err != nil {
		t.Fatalf("read otelcol-config.yaml: %v", err)
	}
	otelText := string(otelRaw)
	if !strings.Contains(otelText, `host.docker.internal:8088`) {
		t.Fatalf("otelcol-config.yaml must scrape host.docker.internal:8088")
	}
	if strings.Contains(otelText, `host.docker.internal:8080`) {
		t.Fatalf("otelcol-config.yaml still contains stale :8080 scrape target")
	}

	// 2. Grafana overview dashboard JSON validity & zero MySQL/tier/component drift
	dashRaw, err := os.ReadFile("observability/grafana/dashboards/xiaolanhe-overview.json")
	if err != nil {
		t.Fatalf("read xiaolanhe-overview.json: %v", err)
	}
	var dash struct {
		Panels []struct {
			ID      int    `json:"id"`
			Title   string `json:"title"`
			Targets []struct {
				Expr string `json:"expr"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if err := json.Unmarshal(dashRaw, &dash); err != nil {
		t.Fatalf("invalid Grafana dashboard JSON: %v", err)
	}
	dashText := string(dashRaw)
	if strings.Contains(dashText, "xiaolanhe_mysql_") {
		t.Fatalf("xiaolanhe-overview.json still references removed xiaolanhe_mysql_* metrics")
	}
	for _, required := range []string{
		"xiaolanhe_postgres_pool_total_connections",
		"xiaolanhe_postgres_pool_acquired_connections",
		"xiaolanhe_http_requests_total",
	} {
		if !strings.Contains(dashText, required) {
			t.Fatalf("xiaolanhe-overview.json missing %q", required)
		}
	}
	for _, p := range dash.Panels {
		for _, target := range p.Targets {
			if p.ID == 1 && (strings.Contains(target.Expr, "tier") || !strings.Contains(target.Expr, "route")) {
				t.Fatalf("panel 1 must aggregate by route (not tier): %s", target.Expr)
			}
			if p.ID == 4 && strings.Contains(target.Expr, "xiaolanhe_assistant_fallbacks_total") && (strings.Contains(target.Expr, "component") || !strings.Contains(target.Expr, "stage")) {
				t.Fatalf("panel 4 fallbacks must aggregate by stage (not component): %s", target.Expr)
			}
		}
	}

	// 3. docker-compose.ecs-2g.yml must keep exact 5 services and exact mem_limit bounds
	composeRaw, err := os.ReadFile("docker-compose.ecs-2g.yml")
	if err != nil {
		t.Fatalf("read docker-compose.ecs-2g.yml: %v", err)
	}
	lines := strings.Split(string(composeRaw), "\n")
	inServices := false
	currentSvc := ""
	services := make(map[string]string)
	for _, line := range lines {
		if strings.TrimSpace(line) == "services:" {
			inServices = true
			continue
		}
		if inServices && len(line) > 0 && line[0] != ' ' && line[0] != '#' {
			break
		}
		if !inServices {
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.HasSuffix(strings.TrimSpace(line), ":") {
			currentSvc = strings.TrimSuffix(strings.TrimSpace(line), ":")
			services[currentSvc] = ""
			continue
		}
		if currentSvc != "" && strings.HasPrefix(line, "    mem_limit:") {
			services[currentSvc] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "mem_limit:"))
		}
	}

	expected := map[string]string{
		"postgres":  "420m",
		"redis":     "96m",
		"lightrag":  "512m",
		"falkordb":  "200m",
		"graphiti":  "256m",
		"searxng":   "256m",
		"xiaolanhe": "192m",
	}
	if len(services) != len(expected) {
		t.Fatalf("docker-compose.ecs-2g.yml must have exact %d services, got %d: %+v", len(expected), len(services), services)
	}
	for svc, wantMem := range expected {
		gotMem, ok := services[svc]
		if !ok {
			t.Fatalf("missing expected service %q in docker-compose.ecs-2g.yml", svc)
		}
		if gotMem != wantMem {
			t.Fatalf("service %q mem_limit changed: want %s, got %s", svc, wantMem, gotMem)
		}
	}

	// 4. XLH_SEARCH_MAX_RESULTS default must stay aligned to 8 across compose and env templates.
	if !strings.Contains(string(composeRaw), "XLH_SEARCH_MAX_RESULTS: ${XLH_SEARCH_MAX_RESULTS:-8}") {
		t.Fatalf("docker-compose.ecs-2g.yml must default XLH_SEARCH_MAX_RESULTS to 8")
	}
	for _, envPath := range []string{"ecs-2g.env.example", "../.env.example"} {
		envRaw, readErr := os.ReadFile(envPath)
		if readErr != nil {
			t.Fatalf("read %s: %v", envPath, readErr)
		}
		if !strings.Contains(string(envRaw), "XLH_SEARCH_MAX_RESULTS=8") {
			t.Fatalf("%s must set XLH_SEARCH_MAX_RESULTS=8", envPath)
		}
	}

	// 5. LightRAG 1.5.7 game-domain entity prompt YAML & Compose wiring contract
	promptRaw, err := os.ReadFile("lightrag/entity_types_game.yaml")
	if err != nil {
		t.Fatalf("read lightrag/entity_types_game.yaml: %v", err)
	}
	if err := validateLightRAGEntityPromptYAML(promptRaw); err != nil {
		t.Fatalf("invalid lightrag/entity_types_game.yaml: %v", err)
	}
	if err := validateComposeLightRAGEnv(composeRaw); err != nil {
		t.Fatalf("invalid docker-compose.ecs-2g.yml lightrag config: %v", err)
	}
	dockerfile, err := os.ReadFile("lightrag/Dockerfile.ecs")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dockerfile), "\nCOPY entity_types_game.yaml "+promptTarget+"\n") {
		t.Fatalf("image must copy the entity prompt to %s", promptTarget)
	}
	rootDockerfile, err := os.ReadFile("../Dockerfile")
	if err != nil {
		t.Fatalf("read ../Dockerfile: %v", err)
	}
	for _, needle := range []string{
		"-o /normalize-knowledge-graph ./cmd/normalize-knowledge-graph",
		"COPY --from=build /normalize-knowledge-graph ./normalize-knowledge-graph",
	} {
		if !strings.Contains(string(rootDockerfile), needle) {
			t.Fatalf("root Dockerfile missing %q", needle)
		}
	}
}

func validateLightRAGEntityPromptYAML(raw []byte) error {
	var profile struct {
		Guidance     string   `yaml:"entity_types_guidance"`
		TextExamples []string `yaml:"entity_extraction_examples"`
		JSONExamples []string `yaml:"entity_extraction_json_examples"`
	}
	if err := yaml.Unmarshal(raw, &profile); err != nil {
		return fmt.Errorf("yaml unmarshal: %w", err)
	}
	if strings.TrimSpace(profile.Guidance) == "" {
		return fmt.Errorf("entity_types_guidance must be non-empty")
	}
	for _, canonicalKey := range []string{
		"Content", "Creature", "Person", "Artifact", "Method",
		"Concept", "Location", "Event", "Organization", "Category", "Data",
	} {
		if !strings.Contains(profile.Guidance, canonicalKey) {
			return fmt.Errorf("entity_types_guidance missing canonical graph key %q", canonicalKey)
		}
	}
	exclIdx := strings.Index(profile.Guidance, "STRICT EXCLUSIONS")
	namingIdx := strings.Index(profile.Guidance, "NAMING CONSISTENCY")
	if exclIdx < 0 || namingIdx <= exclIdx {
		return fmt.Errorf("entity_types_guidance must contain STRICT EXCLUSIONS before NAMING CONSISTENCY")
	}
	introSection := profile.Guidance[:exclIdx]
	exclSection := profile.Guidance[exclIdx:namingIdx]
	namingSection := profile.Guidance[namingIdx:]

	for _, leaked := range []string{"小蓝盒", "xiaolanhe"} {
		if strings.Contains(strings.ToLower(introSection), leaked) {
			return fmt.Errorf("entity_types_guidance intro must not mention brand name %q", leaked)
		}
		if strings.Contains(strings.ToLower(namingSection), leaked) {
			return fmt.Errorf("entity_types_guidance NAMING CONSISTENCY must not mention brand name %q", leaked)
		}
	}
	for _, excluded := range []string{"XiaoLanHe-Knowledge-v1", "XiaoLanHe", "小蓝盒"} {
		if !strings.Contains(exclSection, excluded) {
			return fmt.Errorf("STRICT EXCLUSIONS must explicitly ban %q", excluded)
		}
	}
	if !strings.Contains(strings.ToLower(namingSection), "exact same") && !strings.Contains(namingSection, "同一名称") {
		return fmt.Errorf("NAMING CONSISTENCY must enforce reusing the exact same name across chunks")
	}

	if len(profile.TextExamples) == 0 {
		return fmt.Errorf("entity_extraction_examples must be non-empty")
	}
	for i, ex := range profile.TextExamples {
		if strings.TrimSpace(ex) == "" {
			return fmt.Errorf("entity_extraction_examples[%d] is empty", i)
		}
		if !strings.Contains(ex, "{tuple_delimiter}") || !strings.Contains(ex, "{completion_delimiter}") {
			return fmt.Errorf("entity_extraction_examples[%d] missing LightRAG 1.5.7 delimiters", i)
		}
		for _, leaked := range []string{"小蓝盒", "xiaolanhe"} {
			if strings.Contains(strings.ToLower(ex), leaked) {
				return fmt.Errorf("entity_extraction_examples[%d] must not mention brand name %q", i, leaked)
			}
		}
		if strings.Contains(ex, "赛博朋克 2077") {
			return fmt.Errorf("entity_extraction_examples[%d] contains inconsistent spacing 赛博朋克 2077", i)
		}
	}
	if len(profile.JSONExamples) == 0 {
		return fmt.Errorf("entity_extraction_json_examples must be non-empty")
	}
	for i, ex := range profile.JSONExamples {
		var parsed struct {
			Entities      []map[string]any `json:"entities"`
			Relationships []map[string]any `json:"relationships"`
		}
		if err := json.Unmarshal([]byte(ex), &parsed); err != nil {
			return fmt.Errorf("entity_extraction_json_examples[%d] invalid JSON: %w", i, err)
		}
		if len(parsed.Entities) == 0 || len(parsed.Relationships) == 0 {
			return fmt.Errorf("entity_extraction_json_examples[%d] must include entities and relationships", i)
		}
		for _, leaked := range []string{"小蓝盒", "xiaolanhe"} {
			if strings.Contains(strings.ToLower(ex), leaked) {
				return fmt.Errorf("entity_extraction_json_examples[%d] must not mention brand name %q", i, leaked)
			}
		}
		if strings.Contains(ex, "赛博朋克 2077") {
			return fmt.Errorf("entity_extraction_json_examples[%d] contains inconsistent spacing 赛博朋克 2077", i)
		}
	}
	return nil
}

// LightRAG 1.5.7 resolves bare names under PROMPT_DIR/entity_type.
const promptTarget = "/app/prompts/entity_type/entity_types_game.yaml"

func validateComposeLightRAGEnv(composeRaw []byte) error {
	var doc struct {
		Services map[string]struct {
			Environment map[string]string `yaml:"environment"`
			Volumes     []string          `yaml:"volumes"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(composeRaw, &doc); err != nil {
		return fmt.Errorf("compose yaml unmarshal: %w", err)
	}
	lr, ok := doc.Services["lightrag"]
	if !ok {
		return fmt.Errorf("missing lightrag service")
	}
	if _, deprecated := lr.Environment["ENTITY_TYPES"]; deprecated {
		return fmt.Errorf("deprecated ENTITY_TYPES env var must NOT be set in LightRAG 1.5.7")
	}
	if lr.Environment["ENTITY_TYPE_PROMPT_FILE"] != "entity_types_game.yaml" {
		return fmt.Errorf("ENTITY_TYPE_PROMPT_FILE=%q, want entity_types_game.yaml", lr.Environment["ENTITY_TYPE_PROMPT_FILE"])
	}
	if !strings.Contains(lr.Environment["CHUNK_SIZE"], "800") || !strings.Contains(lr.Environment["CHUNK_OVERLAP_SIZE"], "80") {
		return fmt.Errorf("expected CHUNK_SIZE=800 and CHUNK_OVERLAP_SIZE=80 defaults, got %q / %q", lr.Environment["CHUNK_SIZE"], lr.Environment["CHUNK_OVERLAP_SIZE"])
	}
	for _, v := range lr.Volumes {
		if v == "./lightrag/entity_types_game.yaml:"+promptTarget+":ro" {
			return nil
		}
	}
	return fmt.Errorf("lightrag must mount the prompt read-only at %s", promptTarget)
}

func TestLightRAGEntityPromptAndComposeNegativeValidation(t *testing.T) {
	const validPrompt = `
entity_types_guidance: |
  Content Creature Person Artifact Method Concept Location Event Organization Category Data
  STRICT EXCLUSIONS:
  - XiaoLanHe-Knowledge-v1, XiaoLanHe, 小蓝盒
  NAMING CONSISTENCY:
  - Always reuse the exact same canonical name across all chunks.
entity_extraction_examples:
  - "entity{tuple_delimiter}A{tuple_delimiter}Content{tuple_delimiter}desc\n{completion_delimiter}"
entity_extraction_json_examples:
  - '{"entities":[{"name":"赛博朋克2077"}],"relationships":[{"source":"A","target":"B"}]}'
`
	if err := validateLightRAGEntityPromptYAML([]byte(validPrompt)); err != nil {
		t.Fatalf("expected validPrompt to pass, got %v", err)
	}
	negYAML := map[string]struct{ body, want string }{
		"missing guidance": {
			`entity_extraction_examples: ["entity{tuple_delimiter}A{tuple_delimiter}Content{tuple_delimiter}desc\n{completion_delimiter}"]
entity_extraction_json_examples: ['{"entities":[{"name":"A"}],"relationships":[{"source":"A","target":"B"}]}']`,
			"non-empty",
		},
		"missing delimiters": {
			strings.Replace(validPrompt, "{tuple_delimiter}", " ", -1),
			"delimiters",
		},
		"missing json examples": {
			strings.Split(validPrompt, "entity_extraction_json_examples:")[0],
			"entity_extraction_json_examples",
		},
		"invalid json example": {
			strings.Replace(validPrompt, `'{"entities":[{"name":"赛博朋克2077"}],"relationships":[{"source":"A","target":"B"}]}'`, `"not valid json"`, 1),
			"invalid JSON",
		},
		"intro leaks brand name": {
			strings.Replace(validPrompt, "Content Creature", "for XiaoLanHe (小蓝盒) Content Creature", 1),
			"intro must not mention brand name",
		},
		"exclusions missing envelope header": {
			strings.Replace(validPrompt, "XiaoLanHe-Knowledge-v1, ", "", 1),
			"STRICT EXCLUSIONS must explicitly ban \"XiaoLanHe-Knowledge-v1\"",
		},
		"exclusions missing chinese brand": {
			strings.Replace(validPrompt, ", 小蓝盒", "", 1),
			"STRICT EXCLUSIONS must explicitly ban \"小蓝盒\"",
		},
		"inconsistent cyberpunk spacing": {
			strings.Replace(validPrompt, "赛博朋克2077", "赛博朋克 2077", 1),
			"inconsistent spacing",
		},
	}
	for name, tc := range negYAML {
		t.Run(name, func(t *testing.T) {
			if err := validateLightRAGEntityPromptYAML([]byte(tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q for %s, got %v", tc.want, name, err)
			}
		})
	}

	const valid = `
services:
  lightrag:
    environment:
      ENTITY_TYPE_PROMPT_FILE: entity_types_game.yaml
      CHUNK_SIZE: "800"
      CHUNK_OVERLAP_SIZE: "80"
    volumes:
      - ./lightrag/entity_types_game.yaml:/app/prompts/entity_type/entity_types_game.yaml:ro
`
	if err := validateComposeLightRAGEnv([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, from, to, want string }{
		{"absolute path", "FILE: entity_types_game.yaml", "FILE: /app/entity_types_game.yaml", "ENTITY_TYPE_PROMPT_FILE"},
		{"old mount", "/app/prompts/entity_type/", "/app/", "must mount"},
		{"writable mount", ":ro", ":rw", "read-only"},
		{"deprecated variable", "environment:", "environment:\n      ENTITY_TYPES: '[]'", "deprecated ENTITY_TYPES"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(valid, tc.from, tc.to, 1)
			if err := validateComposeLightRAGEnv([]byte(raw)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}
