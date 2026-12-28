package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type workflowDoc struct {
	On          map[string]struct{ Branches []string }
	Permissions map[string]string
	Concurrency struct {
		Group  string
		Cancel string `yaml:"cancel-in-progress"`
	}
	Jobs map[string]struct {
		Needs   string
		If      string
		Outputs map[string]string
		Steps   []struct {
			ID   string
			Run  string
			Uses string
			With map[string]string
			Env  map[string]string
		}
	}
}

func loadReleaseWorkflow(t *testing.T) ([]byte, workflowDoc) {
	t.Helper()
	files, err := filepath.Glob("../.github/workflows/*.y*ml")
	if err != nil || len(files) != 1 || filepath.Base(files[0]) != "deploy-ecs.yml" {
		t.Fatalf("expected one ECS workflow, got %v (%v)", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var w workflowDoc
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	return data, w
}

func TestWorkflowSeparatesChecksFromRelease(t *testing.T) {
	data, w := loadReleaseWorkflow(t)
	if len(w.On) != 3 || len(w.Jobs) != 3 || len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		t.Fatal("unexpected triggers, jobs or permissions")
	}
	for _, event := range []string{"pull_request", "push"} {
		branches := w.On[event].Branches
		if len(branches) != 1 || branches[0] != "master" {
			t.Fatalf("unexpected %s branches %v", event, branches)
		}
	}
	if _, ok := w.On["workflow_dispatch"]; !ok {
		t.Fatal("manual release missing")
	}
	if !strings.Contains(w.Concurrency.Group, "github.event.pull_request.number") || !strings.Contains(w.Concurrency.Group, "deploy-ecs-master") || w.Concurrency.Cancel != "false" {
		t.Fatal("isolate PRs from serialized releases")
	}
	verify := w.Jobs["verify"]
	if verify.Needs != "" || verify.If != "" {
		t.Fatal("checks must run independently")
	}
	if verify.Outputs["should_deploy"] != "${{ steps.deploy-filter.outputs.should_deploy }}" {
		t.Fatalf("unexpected verify should_deploy output: %q", verify.Outputs["should_deploy"])
	}
	checkout, checks, filter := false, false, false
	for _, step := range verify.Steps {
		if strings.HasPrefix(step.Uses, "actions/checkout@") && step.With["fetch-depth"] == "0" {
			checkout = true
		}
		if strings.Contains(step.Run, `make pr-check BASE_REF="$base"`) {
			checks = true
		}
		if step.ID == "deploy-filter" && strings.Contains(step.Run, "scripts/check-deploy-needed.sh") {
			filter = true
		}
	}
	if !checkout || !checks || !filter {
		t.Fatalf("checks require complete history, baseline pr-check, and deploy-filter (checkout=%v checks=%v filter=%v)", checkout, checks, filter)
	}
	var raw struct{ Jobs map[string]any }
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	checkConfig, err := yaml.Marshal(raw.Jobs["verify"])
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"secrets.", "docker/", "ssh-action", "scp-action", "integration-live", "continue-on-error"} {
		if strings.Contains(string(checkConfig), forbidden) {
			t.Errorf("unexpected %s in checks", forbidden)
		}
	}
	build, deploy := w.Jobs["build-and-push"], w.Jobs["deploy-ecs"]
	const release = "github.ref == 'refs/heads/master' && (github.event_name == 'workflow_dispatch' || (github.event_name == 'push' && needs.verify.outputs.should_deploy == 'true'))"
	if build.Needs != "verify" || build.If != release || deploy.Needs != "build-and-push" || deploy.If != "" {
		t.Fatalf("unexpected release gating: build.Needs=%q build.If=%q deploy.Needs=%q deploy.If=%q", build.Needs, build.If, deploy.Needs, deploy.If)
	}
	if build.Outputs["digest"] != "${{ steps.build.outputs.digest }}" {
		t.Fatalf("unexpected build digest output: %q", build.Outputs["digest"])
	}
}

func TestECSComposeLoopbackBindingAndBudget(t *testing.T) {
	data, err := os.ReadFile("docker-compose.ecs-2g.yml")
	if err != nil {
		t.Fatal(err)
	}
	var compose struct {
		Services map[string]struct {
			Image       string            `yaml:"image"`
			Profiles    []string          `yaml:"profiles"`
			MemLimit    string            `yaml:"mem_limit"`
			Ports       []string          `yaml:"ports"`
			Command     any               `yaml:"command"`
			Environment map[string]string `yaml:"environment"`
			Volumes     []string          `yaml:"volumes"`
			DependsOn   map[string]any    `yaml:"depends_on"`
		} `yaml:"services"`
		Volumes map[string]any `yaml:"volumes"`
	}
	if err := yaml.Unmarshal(data, &compose); err != nil {
		t.Fatal(err)
	}
	wantMem := map[string]string{
		"postgres":  "420m",
		"redis":     "96m",
		"falkordb":  "320m",
		"graphiti":  "256m",
		"searxng":   "256m",
		"xiaolanhe": "192m",
	}
	if len(compose.Services) != len(wantMem) {
		t.Fatalf("expected %d services, got %d", len(wantMem), len(compose.Services))
	}
	for svc, limit := range wantMem {
		got, ok := compose.Services[svc]
		if !ok {
			t.Fatalf("missing service %s", svc)
		}
		if got.MemLimit != limit {
			t.Fatalf("service %s mem_limit=%q, want %q", svc, got.MemLimit, limit)
		}
		if len(got.Profiles) != 0 {
			t.Fatalf("service %s must not require a compose profile, got %v", svc, got.Profiles)
		}
	}

	xlh := compose.Services["xiaolanhe"]
	if len(xlh.Ports) != 1 || xlh.Ports[0] != "${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088" {
		t.Fatalf("unexpected xiaolanhe ports: %v", xlh.Ports)
	}
	for _, dep := range []string{"postgres", "redis", "graphiti"} {
		if _, ok := xlh.DependsOn[dep]; !ok {
			t.Fatalf("xiaolanhe must depend on %q", dep)
		}
	}
	if xlh.Environment["XLH_KNOWLEDGE_PROVIDER"] != "${XLH_KNOWLEDGE_PROVIDER:-graphiti}" {
		t.Fatalf("xiaolanhe XLH_KNOWLEDGE_PROVIDER=%q, want default graphiti", xlh.Environment["XLH_KNOWLEDGE_PROVIDER"])
	}
	if !strings.Contains(xlh.Environment["XLH_GRAPHITI_API_KEY"], ":?") {
		t.Fatalf("xiaolanhe XLH_GRAPHITI_API_KEY must require non-empty value: %q", xlh.Environment["XLH_GRAPHITI_API_KEY"])
	}

	fk := compose.Services["falkordb"]
	if strings.HasSuffix(fk.Image, ":latest") || strings.Contains(fk.Image, ":latest}") {
		t.Fatalf("falkordb must pin a version tag rather than :latest: %q", fk.Image)
	}
	if fk.Command != nil {
		t.Fatalf("falkordb must not override command (use REDIS_ARGS to preserve --loadmodule): %v", fk.Command)
	}
	if !strings.Contains(fk.Environment["REDIS_ARGS"], "--appendonly yes") || !strings.Contains(fk.Environment["REDIS_ARGS"], "/var/lib/falkordb/data") {
		t.Fatalf("falkordb REDIS_ARGS missing RDB/AOF persistence settings: %q", fk.Environment["REDIS_ARGS"])
	}
	if len(fk.Ports) != 0 {
		t.Fatalf("falkordb must not expose public ports: %v", fk.Ports)
	}
	if _, ok := compose.Volumes["xlh-falkordb-data"]; !ok {
		t.Fatal("missing persistent volume xlh-falkordb-data")
	}

	gr := compose.Services["graphiti"]
	if gr.Image != "xlh-graphiti:local" {
		t.Fatalf("graphiti image=%q, want xlh-graphiti:local", gr.Image)
	}
	if len(gr.Ports) != 1 || gr.Ports[0] != "127.0.0.1:9622:9622" {
		t.Fatalf("graphiti must bind loopback only: %v", gr.Ports)
	}
	requiredGraphitiEnv := map[string]string{
		"XLH_GRAPHITI_API_KEY":        "XLH_GRAPHITI_API_KEY:?",
		"GRAPHITI_LLM_BASE_URL":       "XLH_GRAPHITI_LLM_BASE_URL:?",
		"GRAPHITI_LLM_API_KEY":        "XLH_GRAPHITI_LLM_API_KEY:?",
		"GRAPHITI_EMBEDDING_BASE_URL": "XLH_GRAPHITI_EMBEDDING_BASE_URL:?",
		"GRAPHITI_EMBEDDING_API_KEY":  "XLH_GRAPHITI_EMBEDDING_API_KEY:?",
		"GRAPHITI_RERANK_API_KEY":     "XLH_GRAPHITI_RERANK_API_KEY:?",
	}
	for envKey, wantSub := range requiredGraphitiEnv {
		if !strings.Contains(gr.Environment[envKey], wantSub) {
			t.Fatalf("graphiti env %s=%q must require %s", envKey, gr.Environment[envKey], wantSub)
		}
	}
}

func TestCheckDeployNeededScript(t *testing.T) {
	scriptPath, err := filepath.Abs("../scripts/check-deploy-needed.sh")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", scriptPath).CombinedOutput(); err != nil {
		t.Fatalf("bash -n failed: %v\n%s", err, out)
	}

	repo := t.TempDir()
	runGit := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeRepoFile := func(rel, content string) {
		full := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit("init", "-b", "master")
	writeRepoFile("README.md", "init\n")
	runGit("add", ".")
	runGit("commit", "-m", "init")
	base := runGit("rev-parse", "HEAD")

	evalScript := func(eventName, beforeSHA, headSHA string) string {
		cmd := exec.Command("bash", scriptPath)
		cmd.Env = append(os.Environ(),
			"REPO_DIR="+repo,
			"EVENT_NAME="+eventName,
			"PUSH_BASE="+beforeSHA,
			"HEAD_SHA="+headSHA,
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("check-deploy-needed.sh failed: %v\n%s", err, out)
		}
		return strings.TrimSpace(string(out))
	}

	commitChange := func(rel, content string) (string, string) {
		prev := runGit("rev-parse", "HEAD")
		writeRepoFile(rel, content)
		runGit("add", rel)
		runGit("commit", "-m", "touch "+rel)
		return prev, runGit("rev-parse", "HEAD")
	}

	// Non-deploy paths: docs, specs, graphiti tests/README/AppleDouble dotfiles
	for _, rel := range []string{
		"docs/guidance/notes.md",
		"specs/20261228-test/spec.md",
		"deploy/graphiti/tests/test_graphiti_sidecar.py",
		"deploy/graphiti/README.md",
		"deploy/graphiti/._engine.py",
	} {
		prev, head := commitChange(rel, "non-deploy "+rel+"\n")
		if got := evalScript("push", prev, head); got != "false" {
			t.Fatalf("push changing %s = %q, want false", rel, got)
		}
		if rel == "docs/guidance/notes.md" {
			if got := evalScript("workflow_dispatch", prev, head); got != "true" {
				t.Fatalf("workflow_dispatch on docs commit = %q, want true", got)
			}
			if got := evalScript("pull_request", prev, head); got != "false" {
				t.Fatalf("pull_request = %q, want false", got)
			}
			if got := evalScript("push", "0000000000000000000000000000000000000000", head); got != "true" {
				t.Fatalf("all-zero PUSH_BASE = %q, want true (fail-open)", got)
			}
			if got := evalScript("push", "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", head); got != "true" {
				t.Fatalf("unreachable PUSH_BASE = %q, want true (fail-open)", got)
			}
		}
	}

	// Deploy-triggering paths (including Graphiti runtime files)
	for _, rel := range []string{
		"cmd/xiaolanhe/main.go",
		"internal/config/config.go",
		"migrations/postgres/0001_init.sql",
		"prompts/system.txt",
		"frontend/xiaolanhe-web/src/App.tsx",
		"go.mod",
		"Dockerfile",
		".dockerignore",
		"deploy/docker-compose.ecs-2g.yml",
		"deploy/graphiti/engine.py",
		"deploy/graphiti/Dockerfile.ecs",
		"deploy/graphiti/requirements.txt",
		".github/workflows/deploy-ecs.yml",
		"scripts/check-deploy-needed.sh",
	} {
		prev, head := commitChange(rel, "change "+rel+"\n")
		if got := evalScript("push", prev, head); got != "true" {
			t.Fatalf("push changing %s = %q, want true", rel, got)
		}
	}
	_ = base
}

var graphitiRuntimeFiles = []string{
	"Dockerfile.ecs",
	"adapters.py",
	"app.py",
	"auth.py",
	"config.py",
	"engine.py",
	"requirements.txt",
	"schema.py",
}

func computeExpectedGraphitiSHA(files map[string]string) string {
	var manifest strings.Builder
	for _, name := range graphitiRuntimeFiles {
		sum := sha256.Sum256([]byte(files[name]))
		fmt.Fprintf(&manifest, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	final := sha256.Sum256([]byte(manifest.String()))
	return hex.EncodeToString(final[:])
}

func TestDeployECSInlineScriptBehavior(t *testing.T) {
	_, w := loadReleaseWorkflow(t)
	deploy := w.Jobs["deploy-ecs"]
	if len(deploy.Steps) != 3 {
		t.Fatalf("expected 3 deploy steps (checkout, scp-action, ssh-action), got %d", len(deploy.Steps))
	}
	checkoutStep, scpStep, sshStep := deploy.Steps[0], deploy.Steps[1], deploy.Steps[2]
	if !strings.HasPrefix(checkoutStep.Uses, "actions/checkout@") || checkoutStep.With["persist-credentials"] != "false" {
		t.Fatalf("unexpected deploy checkout step: uses=%q with=%v", checkoutStep.Uses, checkoutStep.With)
	}
	const wantStageTarget = "/tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}"
	const wantSCPSource = "deploy/docker-compose.ecs-2g.yml,deploy/graphiti/Dockerfile.ecs,deploy/graphiti/requirements.txt,deploy/graphiti/*.py"
	if !strings.HasPrefix(scpStep.Uses, "appleboy/scp-action@") ||
		scpStep.With["source"] != wantSCPSource ||
		scpStep.With["target"] != wantStageTarget ||
		scpStep.With["strip_components"] != "1" ||
		strings.EqualFold(scpStep.With["rm"], "true") {
		t.Fatalf("unexpected deploy scp step: uses=%q with=%v", scpStep.Uses, scpStep.With)
	}
	if !strings.HasPrefix(sshStep.Uses, "appleboy/ssh-action@") {
		t.Fatalf("unexpected deploy ssh step: uses=%q", sshStep.Uses)
	}
	if sshStep.Env["COMPOSE_STAGE_DIR"] != scpStep.With["target"] {
		t.Fatalf("ssh env.COMPOSE_STAGE_DIR (%q) must equal scp target (%q)", sshStep.Env["COMPOSE_STAGE_DIR"], scpStep.With["target"])
	}
	if !strings.Contains(","+sshStep.With["envs"]+",", ",COMPOSE_STAGE_DIR,") {
		t.Fatalf("ssh with.envs (%q) must include COMPOSE_STAGE_DIR", sshStep.With["envs"])
	}
	script := sshStep.With["script"]
	if strings.TrimSpace(script) == "" {
		t.Fatal("missing deploy-ecs ssh script")
	}

	// Static safety red lines directly on real inline script
	for _, forbidden := range []string{
		"prune -a",
		"prune --all",
		"> deploy/ecs-2g.env",
		">> deploy/ecs-2g.env",
		"mv deploy/ecs-2g.env",
		"up -d --no-build --no-deps postgres",
		"up -d --no-build --no-deps redis",
		"up -d --no-build --no-deps falkordb",
		"up -d --no-build --no-deps searxng",
	} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("deploy script must not contain %q", forbidden)
		}
	}
	for _, required := range []string{
		"up -d --no-build --no-deps graphiti",
		"up -d --no-build --no-deps xiaolanhe",
		"http://127.0.0.1:9622/health",
		"http://127.0.0.1:8088/healthz",
		"http://127.0.0.1:8088/readyz",
		"xlh-graphiti:rollback",
	} {
		if !strings.Contains(script, required) {
			t.Fatalf("deploy script missing %q", required)
		}
	}

	scriptFile := filepath.Join(t.TempDir(), "deploy.sh")
	if err := os.WriteFile(scriptFile, []byte("#!/usr/bin/env bash\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", scriptFile).CombinedOutput(); err != nil {
		t.Fatalf("bash -n on inline deploy script failed: %v\n%s", err, out)
	}

	const (
		vpcReg        = "crpi-test-vpc.cn-hangzhou.personal.cr.aliyuncs.com"
		repoName      = "red-1/xiaolanhe"
		validDig      = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		curImgID      = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		oldImgID1     = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		oldImgID2     = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		otherID       = "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
		oldGraphImgID = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
		newGraphImgID = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
		oldComp       = "services:\n  xiaolanhe:\n    ports: ['80:8088']\n"
		newComp       = "services:\n  xiaolanhe:\n    ports: ['127.0.0.1:8088:8088']\n"
	)

	stagedGraphitiContent := map[string]string{
		"Dockerfile.ecs":   "FROM python:3.12-slim\n",
		"adapters.py":      "# adapters v2\n",
		"app.py":           "# app v2\n",
		"auth.py":          "# auth v2\n",
		"config.py":        "# config v2\n",
		"engine.py":        "# engine v2\n",
		"requirements.txt": "fastapi==0.115.0\n",
		"schema.py":        "# schema v2\n",
	}
	wantGraphitiSHA := computeExpectedGraphitiSHA(stagedGraphitiContent)
	oldGraphitiSHA := strings.Repeat("9", 64)

	type scenarioOpts struct {
		digest                  string
		containerImgID          string
		configOK                bool
		imagesOut               string
		stageDirOverride        string
		omitStagedCompose       bool
		omitStagedGraphitiFile  string
		noExistingGraphitiDir   bool
		seedAppleDouble         bool
		initialGraphitiRunning  bool
		initialGraphitiExists   bool
		initialGraphitiLocalSHA string
		graphitiLabelOverride   string // force mismatch on inspect after up -d
		graphitiHealthOK        bool
		graphitiRollbackOK      bool
		xiaolanheHealthzOK      bool
		xiaolanheReadyzOK       bool
	}

	runScenario := func(t *testing.T, opts scenarioOpts) (string, string, string, string, string, error) {
		t.Helper()
		workDir := t.TempDir()
		deploySub := filepath.Join(workDir, "deploy")
		if err := os.MkdirAll(deploySub, 0o755); err != nil {
			t.Fatal(err)
		}
		envContent := []byte("XLH_POSTGRES_PASSWORD=supersecret\nXLH_PUBLIC_ORIGIN=https://bluebox.redverse.top\n")
		envFile := filepath.Join(deploySub, "ecs-2g.env")
		if err := os.WriteFile(envFile, envContent, 0o400); err != nil {
			t.Fatal(err)
		}
		composeFile := filepath.Join(deploySub, "docker-compose.ecs-2g.yml")
		if err := os.WriteFile(composeFile, []byte(oldComp), 0o644); err != nil {
			t.Fatal(err)
		}
		if !opts.noExistingGraphitiDir {
			oldGraphitiDir := filepath.Join(deploySub, "graphiti")
			if err := os.MkdirAll(oldGraphitiDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(oldGraphitiDir, "engine.py"), []byte("# old engine\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if opts.seedAppleDouble {
				if err := os.WriteFile(filepath.Join(deploySub, "._graphiti"), []byte("junk"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(oldGraphitiDir, "._engine.py"), []byte("junk"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}

		stageDir := opts.stageDirOverride
		if stageDir == "" {
			var err error
			stageDir, err = os.MkdirTemp("/tmp", "xlh-compose-sync-test-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(stageDir) })
			if !opts.omitStagedCompose {
				if err := os.WriteFile(filepath.Join(stageDir, "docker-compose.ecs-2g.yml"), []byte(newComp), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			stagedGraphitiDir := filepath.Join(stageDir, "graphiti")
			if err := os.MkdirAll(stagedGraphitiDir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, body := range stagedGraphitiContent {
				if name == opts.omitStagedGraphitiFile {
					continue
				}
				if err := os.WriteFile(filepath.Join(stagedGraphitiDir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}

		stateDir := filepath.Join(workDir, "stub-state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeState := func(name, val string) {
			if err := os.WriteFile(filepath.Join(stateDir, name), []byte(val), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		writeState("local_graphiti_sha", opts.initialGraphitiLocalSHA)
		writeState("local_graphiti_img", oldGraphImgID)
		if opts.initialGraphitiExists {
			writeState("container_graphiti_img", oldGraphImgID)
			writeState("container_graphiti_sha", opts.initialGraphitiLocalSHA)
			if opts.initialGraphitiRunning {
				writeState("container_graphiti_running", "1")
			} else {
				writeState("container_graphiti_running", "0")
			}
		} else {
			writeState("container_graphiti_img", "")
			writeState("container_graphiti_sha", "")
			writeState("container_graphiti_running", "0")
		}
		writeState("rolled_back", "0")

		logFile := filepath.Join(workDir, "docker.log")
		binDir := filepath.Join(workDir, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}

		dockerStub := `#!/usr/bin/env bash
set -euo pipefail
echo "docker $*" >> "$STUB_LOG"
case "${1:-}" in
  login)
    cat >/dev/null
    ;;
  image)
    if [ "${2:-}" = "inspect" ]; then
      target="${!#}"
      if [ "$target" = "xlh-graphiti:local" ]; then
        if printf '%s' "$*" | grep -q 'source_sha256'; then
          cat "$STUB_STATE/local_graphiti_sha"
        else
          cat "$STUB_STATE/local_graphiti_img"
        fi
      else
        echo "$STUB_EXPECTED_ID"
      fi
    elif [ "${2:-}" = "prune" ]; then
      echo "pruned"
    fi
    ;;
  tag)
    src="${2:-}"
    dst="${3:-}"
    if [ "$dst" = "xlh-graphiti:local" ] && [ "$src" = "$STUB_OLD_GRAPHITI_IMG" ]; then
      printf '%s' "$STUB_OLD_GRAPHITI_IMG" > "$STUB_STATE/local_graphiti_img"
      printf '%s' "$STUB_OLD_GRAPHITI_SHA" > "$STUB_STATE/local_graphiti_sha"
      printf '1' > "$STUB_STATE/rolled_back"
    fi
    ;;
  compose)
    if printf '%s\n' "$*" | grep -q ' config --quiet'; then
      if [ "$STUB_CONFIG_OK" != "1" ]; then
        echo "invalid compose config" >&2
        exit 1
      fi
    elif printf '%s\n' "$*" | grep -q ' build '; then
      sha="$(printf '%s\n' "$*" | sed -n 's/.*GRAPHITI_SOURCE_SHA256=\([a-f0-9]\{64\}\).*/\1/p')"
      printf '%s' "$sha" > "$STUB_STATE/local_graphiti_sha"
      printf '%s' "$STUB_NEW_GRAPHITI_IMG" > "$STUB_STATE/local_graphiti_img"
    elif printf '%s\n' "$*" | grep -q ' up -d --no-build --no-deps graphiti'; then
      cp "$STUB_STATE/local_graphiti_img" "$STUB_STATE/container_graphiti_img"
      cp "$STUB_STATE/local_graphiti_sha" "$STUB_STATE/container_graphiti_sha"
      printf '1' > "$STUB_STATE/container_graphiti_running"
    elif printf '%s\n' "$*" | grep -q ' ps --status running -q graphiti'; then
      if [ "$(cat "$STUB_STATE/container_graphiti_running")" = "1" ]; then
        echo "cid-graphiti-1"
      fi
    elif printf '%s\n' "$*" | grep -q ' ps -a -q graphiti'; then
      if [ -n "$(cat "$STUB_STATE/container_graphiti_img")" ]; then
        echo "cid-graphiti-1"
      fi
    elif printf '%s\n' "$*" | grep -q ' ps --status running -q xiaolanhe'; then
      echo "cid-xiaolanhe-1"
    elif printf '%s\n' "$*" | grep -q ' port xiaolanhe 8088'; then
      echo "127.0.0.1:8088"
    elif printf '%s\n' "$*" | grep -q ' logs --tail 50 graphiti'; then
      echo "STUB_GRAPHITI_LOG_LINE_50"
    elif printf '%s\n' "$*" | grep -q ' logs --tail 50 xiaolanhe'; then
      echo "STUB_XIAOLANHE_LOG_LINE_50"
    fi
    ;;
  inspect)
    target="${!#}"
    if [ "$target" = "cid-graphiti-1" ]; then
      if printf '%s' "$*" | grep -q 'source_sha256'; then
        if [ -n "$STUB_GRAPHITI_LABEL_OVERRIDE" ] && [ "$(cat "$STUB_STATE/rolled_back")" != "1" ]; then
          echo "$STUB_GRAPHITI_LABEL_OVERRIDE"
        else
          cat "$STUB_STATE/container_graphiti_sha"
        fi
      else
        cat "$STUB_STATE/container_graphiti_img"
      fi
    else
      echo "$STUB_CONTAINER_IMG_ID"
    fi
    ;;
  images)
    printf '%s' "$STUB_IMAGES_OUT"
    ;;
  rmi)
    ;;
esac
`
		curlStub := `#!/usr/bin/env bash
set -euo pipefail
url="${!#}"
echo "curl $url" >> "$STUB_LOG"
case "$url" in
  http://127.0.0.1:9622/health)
    if [ "$(cat "$STUB_STATE/rolled_back")" = "1" ]; then
      [ "$STUB_GRAPHITI_ROLLBACK_OK" = "1" ] && exit 0 || exit 22
    fi
    [ "$STUB_GRAPHITI_HEALTH_OK" = "1" ] && exit 0 || exit 22
    ;;
  http://127.0.0.1:8088/healthz)
    [ "$STUB_XIAOLANHE_HEALTHZ_OK" = "1" ] && exit 0 || exit 22
    ;;
  http://127.0.0.1:8088/readyz)
    [ "$STUB_XIAOLANHE_READYZ_OK" = "1" ] && exit 0 || exit 22
    ;;
  *)
    exit 22
    ;;
esac
`
		if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte(dockerStub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte(curlStub), 0o755); err != nil {
			t.Fatal(err)
		}

		boolStr := func(v bool) string {
			if v {
				return "1"
			}
			return "0"
		}

		cmd := exec.Command("bash", scriptFile)
		cmd.Env = append(os.Environ(),
			"PATH="+binDir+":"+os.Getenv("PATH"),
			"ACR_VPC_REGISTRY="+vpcReg,
			"ACR_REPO="+repoName,
			"ACR_USERNAME=tester",
			"ACR_PASSWORD=testpass",
			"IMAGE_TAG=abc1234",
			"IMAGE_DIGEST="+opts.digest,
			"COMPOSE_STAGE_DIR="+stageDir,
			"XLH_DEPLOY_DIR="+workDir,
			"XLH_GRAPHITI_HEALTH_ATTEMPTS=2",
			"XLH_GRAPHITI_ROLLBACK_ATTEMPTS=2",
			"XLH_HEALTH_ATTEMPTS=2",
			"XLH_HEALTH_INTERVAL=0",
			"STUB_LOG="+logFile,
			"STUB_STATE="+stateDir,
			"STUB_EXPECTED_ID="+curImgID,
			"STUB_CONTAINER_IMG_ID="+opts.containerImgID,
			"STUB_OLD_GRAPHITI_IMG="+oldGraphImgID,
			"STUB_NEW_GRAPHITI_IMG="+newGraphImgID,
			"STUB_OLD_GRAPHITI_SHA="+oldGraphitiSHA,
			"STUB_GRAPHITI_LABEL_OVERRIDE="+opts.graphitiLabelOverride,
			"STUB_CONFIG_OK="+boolStr(opts.configOK),
			"STUB_GRAPHITI_HEALTH_OK="+boolStr(opts.graphitiHealthOK),
			"STUB_GRAPHITI_ROLLBACK_OK="+boolStr(opts.graphitiRollbackOK),
			"STUB_XIAOLANHE_HEALTHZ_OK="+boolStr(opts.xiaolanheHealthzOK),
			"STUB_XIAOLANHE_READYZ_OK="+boolStr(opts.xiaolanheReadyzOK),
			"STUB_IMAGES_OUT="+opts.imagesOut,
		)
		out, err := cmd.CombinedOutput()

		// Verify ecs-2g.env remained strictly byte-identical and 0400 read-only.
		afterEnv, readErr := os.ReadFile(envFile)
		if readErr != nil || !bytes.Equal(afterEnv, envContent) {
			t.Fatalf("deploy/ecs-2g.env was modified or unreadable: err=%v", readErr)
		}
		if fi, statErr := os.Stat(envFile); statErr != nil || fi.Mode().Perm() != 0o400 {
			t.Fatalf("deploy/ecs-2g.env permissions changed: err=%v mode=%v", statErr, fi.Mode().Perm())
		}
		// Temporary staging artifacts must never remain behind.
		for _, tempPath := range []string{
			filepath.Join(deploySub, ".docker-compose.ecs-2g.yml.next"),
			filepath.Join(deploySub, ".graphiti.next"),
			filepath.Join(deploySub, ".graphiti.prev"),
		} {
			if _, statErr := os.Stat(tempPath); !os.IsNotExist(statErr) {
				t.Fatalf("expected temp artifact %s cleaned up, statErr=%v", tempPath, statErr)
			}
		}
		afterComp, _ := os.ReadFile(composeFile)
		logBytes, _ := os.ReadFile(logFile)
		return string(out), string(logBytes), string(afterComp), workDir, stageDir, err
	}

	t.Run("graphiti_label_matches_and_healthy_skips_build_cleans_appledouble_and_rolls_xiaolanhe", func(t *testing.T) {
		mixedImages := strings.Join([]string{
			vpcReg + "/" + repoName + ":latest " + curImgID,
			vpcReg + "/" + repoName + ":<none> " + oldImgID1,
			vpcReg + "/" + repoName + ":oldsha1 " + oldImgID1,
			vpcReg + "/" + repoName + ":oldsha2 " + oldImgID2,
			"xlh-graphiti:local " + oldGraphImgID,
			"xlh-graphiti:rollback " + oldGraphImgID,
			"pgvector/pgvector:pg17 " + otherID,
			"redis:7.4-alpine " + otherID,
			"falkordb/falkordb-server:v4.24.1 " + otherID,
			"searxng/searxng:latest " + otherID,
			vpcReg + "/red-1/kirastream-api:latest " + otherID,
		}, "\n") + "\n"

		out, logStr, afterComp, workDir, stageDir, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          curImgID,
			configOK:                true,
			imagesOut:               mixedImages,
			seedAppleDouble:         true,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  true,
			initialGraphitiLocalSHA: wantGraphitiSHA,
			graphitiHealthOK:        true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       true,
		})
		if err != nil {
			t.Fatalf("expected success, got %v\nout=%s\nlog=%s", err, out, logStr)
		}
		if afterComp != newComp {
			t.Fatalf("expected compose updated atomically, got:\n%s", afterComp)
		}
		if _, statErr := os.Stat(stageDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected stage dir %s removed by trap, statErr=%v", stageDir, statErr)
		}
		// AppleDouble files must be cleaned and tests/ must not be synced.
		for _, absent := range []string{
			filepath.Join(workDir, "deploy", "._graphiti"),
			filepath.Join(workDir, "deploy", "graphiti", "._engine.py"),
			filepath.Join(workDir, "deploy", "graphiti", "tests"),
		} {
			if _, statErr := os.Stat(absent); !os.IsNotExist(statErr) {
				t.Fatalf("expected %s absent, statErr=%v", absent, statErr)
			}
		}
		if strings.Contains(logStr, " compose ") && strings.Contains(logStr, " build ") {
			t.Fatalf("expected graphiti build skipped when label matches, got log:\n%s", logStr)
		}
		gHealthIdx := strings.Index(logStr, "curl http://127.0.0.1:9622/health")
		pullIdx := strings.Index(logStr, "pull xiaolanhe")
		healthzIdx := strings.Index(logStr, "curl http://127.0.0.1:8088/healthz")
		readyzIdx := strings.Index(logStr, "curl http://127.0.0.1:8088/readyz")
		if gHealthIdx < 0 || pullIdx <= gHealthIdx || healthzIdx <= pullIdx || readyzIdx <= healthzIdx {
			t.Fatalf("unexpected deploy order (9622=%d pull=%d healthz=%d readyz=%d):\n%s", gHealthIdx, pullIdx, healthzIdx, readyzIdx, logStr)
		}
		if !strings.Contains(logStr, "docker rmi "+vpcReg+"/"+repoName+":oldsha1") || !strings.Contains(logStr, "docker rmi "+vpcReg+"/"+repoName+":oldsha2") {
			t.Fatalf("expected stale xiaolanhe tags removed, got:\n%s", logStr)
		}
		for _, protected := range []string{
			"docker rmi " + vpcReg + "/" + repoName + ":latest",
			"docker rmi xlh-graphiti:local",
			"docker rmi xlh-graphiti:rollback",
			"docker rmi pgvector/pgvector:pg17",
			"docker rmi falkordb/falkordb-server:v4.24.1",
			"docker rmi " + vpcReg + "/red-1/kirastream-api:latest",
		} {
			if strings.Contains(logStr, protected) {
				t.Fatalf("protected image was removed: %s\nlog=%s", protected, logStr)
			}
		}
		if !strings.Contains(logStr, "docker image prune -f") || strings.Contains(logStr, "prune -a") {
			t.Fatalf("expected plain docker image prune -f only, got:\n%s", logStr)
		}
	})

	t.Run("graphiti_label_matches_but_container_stopped_recovers_without_rebuild", func(t *testing.T) {
		out, logStr, _, _, _, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          curImgID,
			configOK:                true,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  false,
			initialGraphitiLocalSHA: wantGraphitiSHA,
			graphitiHealthOK:        true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       true,
		})
		if err != nil {
			t.Fatalf("expected recovery of stopped graphiti container, got %v\nout=%s\nlog=%s", err, out, logStr)
		}
		if strings.Contains(logStr, " build ") {
			t.Fatalf("must not rebuild when label already matches:\n%s", logStr)
		}
		upGraphIdx := strings.Index(logStr, "up -d --no-build --no-deps graphiti")
		gHealthIdx := strings.Index(logStr, "curl http://127.0.0.1:9622/health")
		pullIdx := strings.Index(logStr, "pull xiaolanhe")
		if upGraphIdx < 0 || gHealthIdx <= upGraphIdx || pullIdx <= gHealthIdx {
			t.Fatalf("expected stopped graphiti recovered and verified before xiaolanhe:\n%s", logStr)
		}
	})

	t.Run("graphiti_label_changed_tags_rollback_builds_verifies_9622_before_xiaolanhe", func(t *testing.T) {
		out, logStr, _, _, _, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          curImgID,
			configOK:                true,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  true,
			initialGraphitiLocalSHA: oldGraphitiSHA,
			graphitiHealthOK:        true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       true,
		})
		if err != nil {
			t.Fatalf("expected graphiti rebuild + xiaolanhe deploy success, got %v\nout=%s\nlog=%s", err, out, logStr)
		}
		tagIdx := strings.Index(logStr, "docker tag "+oldGraphImgID+" xlh-graphiti:rollback")
		buildIdx := strings.Index(logStr, "build --build-arg GRAPHITI_SOURCE_SHA256="+wantGraphitiSHA+" graphiti")
		upGraphIdx := strings.Index(logStr, "up -d --no-build --no-deps graphiti")
		gHealthIdx := strings.Index(logStr, "curl http://127.0.0.1:9622/health")
		pullIdx := strings.Index(logStr, "pull xiaolanhe")
		if tagIdx < 0 || buildIdx <= tagIdx || upGraphIdx <= buildIdx || gHealthIdx <= upGraphIdx || pullIdx <= gHealthIdx {
			t.Fatalf("unexpected rebuild ordering (tag=%d build=%d up=%d health=%d pull=%d):\n%s", tagIdx, buildIdx, upGraphIdx, gHealthIdx, pullIdx, logStr)
		}
	})

	t.Run("graphiti_health_failure_rolls_back_and_blocks_xiaolanhe", func(t *testing.T) {
		out, logStr, _, _, _, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          curImgID,
			configOK:                true,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  true,
			initialGraphitiLocalSHA: oldGraphitiSHA,
			graphitiHealthOK:        false,
			graphitiRollbackOK:      true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       true,
		})
		if err == nil {
			t.Fatalf("expected non-zero exit when graphiti health fails even after rollback, out=%s", out)
		}
		if !strings.Contains(out, "STUB_GRAPHITI_LOG_LINE_50") {
			t.Fatalf("expected graphiti logs dumped on failure:\n%s", out)
		}
		if !strings.Contains(logStr, "docker tag "+oldGraphImgID+" xlh-graphiti:local") {
			t.Fatalf("expected xlh-graphiti:local rolled back to old image:\n%s", logStr)
		}
		if strings.Count(logStr, "up -d --no-build --no-deps graphiti") < 2 {
			t.Fatalf("expected second graphiti up -d for rollback:\n%s", logStr)
		}
		for _, blocked := range []string{"pull xiaolanhe", "up -d --no-build --no-deps xiaolanhe", "docker rmi", "docker image prune"} {
			if strings.Contains(logStr, blocked) {
				t.Fatalf("must block %q when graphiti fails:\n%s", blocked, logStr)
			}
		}
	})

	t.Run("graphiti_label_mismatch_rolls_back_and_blocks_xiaolanhe", func(t *testing.T) {
		out, logStr, _, _, _, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          curImgID,
			configOK:                true,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  true,
			initialGraphitiLocalSHA: oldGraphitiSHA,
			graphitiLabelOverride:   strings.Repeat("0", 64),
			graphitiHealthOK:        true,
			graphitiRollbackOK:      true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       true,
		})
		if err == nil {
			t.Fatalf("expected failure on graphiti label mismatch, out=%s", out)
		}
		if !strings.Contains(logStr, "docker tag "+oldGraphImgID+" xlh-graphiti:local") {
			t.Fatalf("expected rollback on label mismatch:\n%s", logStr)
		}
		if strings.Contains(logStr, "pull xiaolanhe") || strings.Contains(logStr, "up -d --no-build --no-deps xiaolanhe") {
			t.Fatalf("must block xiaolanhe on graphiti label mismatch:\n%s", logStr)
		}
	})

	t.Run("clean_first_deploy_without_existing_graphiti_dir_succeeds", func(t *testing.T) {
		out, logStr, afterComp, workDir, _, err := runScenario(t, scenarioOpts{
			digest:                 validDig,
			containerImgID:         curImgID,
			configOK:               true,
			noExistingGraphitiDir:  true,
			initialGraphitiExists:  false,
			initialGraphitiRunning: false,
			graphitiHealthOK:       true,
			xiaolanheHealthzOK:     true,
			xiaolanheReadyzOK:      true,
		})
		if err != nil {
			t.Fatalf("expected clean first-time deploy to succeed, got %v\nout=%s\nlog=%s", err, out, logStr)
		}
		if afterComp != newComp {
			t.Fatalf("expected compose updated, got:\n%s", afterComp)
		}
		engineBytes, readErr := os.ReadFile(filepath.Join(workDir, "deploy", "graphiti", "engine.py"))
		if readErr != nil || string(engineBytes) != "# engine v2\n" {
			t.Fatalf("expected synced engine.py, err=%v got=%q", readErr, engineBytes)
		}
	})

	t.Run("invalid_compose_preserves_existing_compose_and_graphiti", func(t *testing.T) {
		out, logStr, afterComp, workDir, stageDir, err := runScenario(t, scenarioOpts{
			digest:                 validDig,
			containerImgID:         curImgID,
			configOK:               false,
			initialGraphitiExists:  true,
			initialGraphitiRunning: true,
			graphitiHealthOK:       true,
			xiaolanheHealthzOK:     true,
			xiaolanheReadyzOK:      true,
		})
		if err == nil {
			t.Fatalf("expected failure on bad compose, out=%s", out)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain byte-identical on config validation failure")
		}
		engineBytes, readErr := os.ReadFile(filepath.Join(workDir, "deploy", "graphiti", "engine.py"))
		if readErr != nil || string(engineBytes) != "# old engine\n" {
			t.Fatalf("existing deploy/graphiti/engine.py must remain untouched on config failure: err=%v got=%q", readErr, engineBytes)
		}
		if _, statErr := os.Stat(stageDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected stage dir cleaned up on config failure, statErr=%v", statErr)
		}
		for _, forbidden := range []string{" build ", "pull xiaolanhe", "up -d", "docker rmi", "docker image prune"} {
			if strings.Contains(logStr, forbidden) {
				t.Fatalf("must not run %q when config validation fails:\n%s", forbidden, logStr)
			}
		}
	})

	t.Run("missing_staged_graphiti_file_preserves_existing_files", func(t *testing.T) {
		out, logStr, afterComp, workDir, _, err := runScenario(t, scenarioOpts{
			digest:                 validDig,
			containerImgID:         curImgID,
			configOK:               true,
			omitStagedGraphitiFile: "engine.py",
			graphitiHealthOK:       true,
			xiaolanheHealthzOK:     true,
			xiaolanheReadyzOK:      true,
		})
		if err == nil {
			t.Fatalf("expected failure when staged graphiti file missing, out=%s", out)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain untouched")
		}
		engineBytes, _ := os.ReadFile(filepath.Join(workDir, "deploy", "graphiti", "engine.py"))
		if string(engineBytes) != "# old engine\n" {
			t.Fatalf("existing deploy/graphiti/engine.py must remain untouched, got %q", engineBytes)
		}
		if strings.Contains(logStr, "up -d") || strings.Contains(logStr, " build ") {
			t.Fatalf("must not build or deploy when staged file missing:\n%s", logStr)
		}
	})

	t.Run("xiaolanhe_readyz_failure_skips_cleanup_even_when_healthz_ok", func(t *testing.T) {
		stale := vpcReg + "/" + repoName + ":oldsha1 " + oldImgID1 + "\n"
		out, logStr, _, _, _, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          curImgID,
			configOK:                true,
			imagesOut:               stale,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  true,
			initialGraphitiLocalSHA: wantGraphitiSHA,
			graphitiHealthOK:        true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       false,
		})
		if err == nil {
			t.Fatalf("expected failure when /readyz fails, out=%s", out)
		}
		if !strings.Contains(out, "STUB_XIAOLANHE_LOG_LINE_50") {
			t.Fatalf("expected xiaolanhe logs on /readyz failure:\n%s", out)
		}
		if strings.Contains(logStr, "docker rmi") || strings.Contains(logStr, "docker image prune") {
			t.Fatalf("must skip cleanup when /readyz fails:\n%s", logStr)
		}
	})

	t.Run("invalid_stage_dir_fails_without_deleting_non_allowlisted_dir", func(t *testing.T) {
		nonAllowlisted := t.TempDir()
		canary := filepath.Join(nonAllowlisted, "keep.txt")
		if err := os.WriteFile(canary, []byte("precious"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, logStr, afterComp, _, _, err := runScenario(t, scenarioOpts{
			digest:           validDig,
			containerImgID:   curImgID,
			configOK:         true,
			stageDirOverride: nonAllowlisted,
		})
		if err == nil {
			t.Fatalf("expected failure on non-allowlisted COMPOSE_STAGE_DIR, out=%s", out)
		}
		gotCanary, readErr := os.ReadFile(canary)
		if readErr != nil || string(gotCanary) != "precious" {
			t.Fatalf("non-allowlisted dir/canary must not be deleted by trap: err=%v got=%q", readErr, gotCanary)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain untouched on invalid stage dir")
		}
		if strings.Contains(logStr, "up -d") || strings.Contains(logStr, "docker rmi") {
			t.Fatalf("must not deploy or prune on invalid stage dir:\n%s", logStr)
		}
	})

	t.Run("invalid_digest_fails_fast_without_docker_calls", func(t *testing.T) {
		out, logStr, afterComp, _, _, err := runScenario(t, scenarioOpts{
			digest: "not-a-digest", containerImgID: curImgID, configOK: true,
		})
		if err == nil {
			t.Fatalf("expected failure on invalid digest, out=%s", out)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain untouched on invalid digest")
		}
		if strings.Contains(logStr, "docker ") {
			t.Fatalf("must not invoke docker on invalid digest:\n%s", logStr)
		}
	})

	t.Run("xiaolanhe_image_id_mismatch_prints_logs_and_skips_cleanup", func(t *testing.T) {
		stale := vpcReg + "/" + repoName + ":oldsha1 " + oldImgID1 + "\n"
		out, logStr, _, _, _, err := runScenario(t, scenarioOpts{
			digest:                  validDig,
			containerImgID:          oldImgID1,
			configOK:                true,
			imagesOut:               stale,
			initialGraphitiExists:   true,
			initialGraphitiRunning:  true,
			initialGraphitiLocalSHA: wantGraphitiSHA,
			graphitiHealthOK:        true,
			xiaolanheHealthzOK:      true,
			xiaolanheReadyzOK:       true,
		})
		if err == nil {
			t.Fatalf("expected failure on running container image mismatch, out=%s", out)
		}
		if !strings.Contains(out, "STUB_XIAOLANHE_LOG_LINE_50") {
			t.Fatalf("expected container tail logs on image mismatch, got:\n%s", out)
		}
		if strings.Contains(logStr, "docker rmi") || strings.Contains(logStr, "docker image prune") {
			t.Fatalf("must skip image cleanup when image verification fails:\n%s", logStr)
		}
	})
}
