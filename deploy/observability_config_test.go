package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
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
}
