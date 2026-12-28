package main

import (
	"encoding/json"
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

	// 3. docker-compose.ecs-2g.yml must keep exact 6 Graphiti-native services totaling 1540m
	composeRaw, err := os.ReadFile("docker-compose.ecs-2g.yml")
	if err != nil {
		t.Fatalf("read docker-compose.ecs-2g.yml: %v", err)
	}
	var compose struct {
		Services map[string]struct {
			Image       string            `yaml:"image"`
			Build       any               `yaml:"build"`
			Profiles    []string          `yaml:"profiles"`
			MemLimit    string            `yaml:"mem_limit"`
			Command     []string          `yaml:"command"`
			Environment map[string]string `yaml:"environment"`
			DependsOn   map[string]any    `yaml:"depends_on"`
		} `yaml:"services"`
		Volumes map[string]any `yaml:"volumes"`
	}
	if err := yaml.Unmarshal(composeRaw, &compose); err != nil {
		t.Fatalf("unmarshal docker-compose.ecs-2g.yml: %v", err)
	}

	expected := map[string]string{
		"postgres":  "420m",
		"redis":     "96m",
		"falkordb":  "320m",
		"graphiti":  "256m",
		"searxng":   "256m",
		"xiaolanhe": "192m",
	}
	if len(compose.Services) != len(expected) {
		t.Fatalf("docker-compose.ecs-2g.yml must have exact %d services, got %d: %+v", len(expected), len(compose.Services), compose.Services)
	}
	for svc, wantMem := range expected {
		got, ok := compose.Services[svc]
		if !ok {
			t.Fatalf("missing expected service %q in docker-compose.ecs-2g.yml", svc)
		}
		if got.MemLimit != wantMem {
			t.Fatalf("service %q mem_limit changed: want %s, got %s", svc, wantMem, got.MemLimit)
		}
		if len(got.Profiles) != 0 {
			t.Fatalf("service %q must run in default stack without profiles, got %v", svc, got.Profiles)
		}
	}
	pg := compose.Services["postgres"]
	if pg.Build != nil || pg.Image != "${XLH_POSTGRES_IMAGE:-pgvector/pgvector:pg17}" {
		t.Fatalf("postgres must use official pgvector/pgvector:pg17 image without custom build, got image=%q build=%v", pg.Image, pg.Build)
	}
	for _, arg := range pg.Command {
		if strings.Contains(arg, "shared_preload_libraries") || strings.Contains(arg, "age") {
			t.Fatalf("postgres command must not preload Apache AGE: %v", pg.Command)
		}
	}
	if strings.Contains(string(composeRaw), "XLH_LIGHTRAG_") {
		t.Fatal("docker-compose.ecs-2g.yml must not reference XLH_LIGHTRAG_* variables")
	}
	if _, leakedVol := compose.Volumes["xlh-lightrag-data"]; leakedVol {
		t.Fatal("docker-compose.ecs-2g.yml must remove xlh-lightrag-data volume")
	}

	// 4. docker-compose.middleware.yml must use pgvector/pgvector:pg17
	mwRaw, err := os.ReadFile("docker-compose.middleware.yml")
	if err != nil {
		t.Fatalf("read docker-compose.middleware.yml: %v", err)
	}
	var mw struct {
		Services map[string]struct {
			Image string `yaml:"image"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(mwRaw, &mw); err != nil {
		t.Fatalf("unmarshal docker-compose.middleware.yml: %v", err)
	}
	if mw.Services["postgres"].Image != "pgvector/pgvector:pg17" {
		t.Fatalf("docker-compose.middleware.yml postgres image=%q, want pgvector/pgvector:pg17", mw.Services["postgres"].Image)
	}

	// 5. XLH_SEARCH_MAX_RESULTS default must stay aligned to 8 across compose and env templates.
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
		if strings.Contains(string(envRaw), "XLH_LIGHTRAG_") {
			t.Fatalf("%s must not reference legacy XLH_LIGHTRAG_* variables", envPath)
		}
	}

	// 6. Graphiti Dockerfile.ecs must declare ARG/LABEL source_sha256 AFTER COPY *.py so pip cache stays intact
	graphitiDockerfileRaw, err := os.ReadFile("graphiti/Dockerfile.ecs")
	if err != nil {
		t.Fatalf("read graphiti/Dockerfile.ecs: %v", err)
	}
	graphitiDockerfile := string(graphitiDockerfileRaw)
	copyIdx := strings.Index(graphitiDockerfile, "COPY config.py auth.py schema.py adapters.py engine.py app.py /app/")
	argIdx := strings.Index(graphitiDockerfile, "ARG GRAPHITI_SOURCE_SHA256=")
	labelIdx := strings.Index(graphitiDockerfile, `LABEL xlh.graphiti.source_sha256="${GRAPHITI_SOURCE_SHA256}"`)
	if copyIdx < 0 || argIdx <= copyIdx || labelIdx <= argIdx {
		t.Fatalf("graphiti/Dockerfile.ecs must declare ARG GRAPHITI_SOURCE_SHA256 and LABEL xlh.graphiti.source_sha256 after COPY *.py (copy=%d arg=%d label=%d)", copyIdx, argIdx, labelIdx)
	}

	// 7. Root Dockerfile must not build or copy removed normalize-knowledge-graph CLI
	rootDockerfileRaw, err := os.ReadFile("../Dockerfile")
	if err != nil {
		t.Fatalf("read ../Dockerfile: %v", err)
	}
	rootDockerfile := string(rootDockerfileRaw)
	if strings.Contains(rootDockerfile, "normalize-knowledge-graph") || strings.Contains(rootDockerfile, "import-knowledge") {
		t.Fatalf("root Dockerfile must not reference removed legacy CLIs")
	}
	for _, needle := range []string{
		"-o /xiaolanhe ./cmd/xiaolanhe",
		"-o /ingest-steam ./cmd/ingest-steam",
		"-o /ingest-community ./cmd/ingest-community",
		"-o /eval-live ./cmd/eval-live",
		"-o /ingest-knowledge-wiki ./cmd/ingest-knowledge-wiki",
	} {
		if !strings.Contains(rootDockerfile, needle) {
			t.Fatalf("root Dockerfile missing %q", needle)
		}
	}
}
