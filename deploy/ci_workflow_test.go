package main

import (
	"os"
	"os/exec"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRepositoryGatesDoNotCollectGeneratedPythonBytecode(t *testing.T) {
	workflowBytes, err := os.ReadFile("../.github/workflows/deploy-ecs.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Env map[string]string `yaml:"env"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(workflowBytes, &workflow); err != nil {
		t.Fatalf("parse CI workflow: %v", err)
	}
	verify, ok := workflow.Jobs["verify"]
	if !ok {
		t.Fatal("CI verify job is missing")
	}
	if got := verify.Env["PYTHONDONTWRITEBYTECODE"]; got != "1" {
		t.Fatalf("CI verify job must prevent every Python step from writing bytecode into the checkout: got %q", got)
	}

	for _, path := range []string{
		"deploy/graphiti/__pycache__/engine.cpython-312.pyc",
		"scripts/__pycache__/ci-openai-stub.cpython-312.pyc",
		"scripts/ci-openai-stub.pyc",
	} {
		command := exec.Command("git", "check-ignore", "--no-index", "--quiet", path)
		command.Dir = ".."
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("generated Python bytecode %q must be ignored: %v\n%s", path, err, output)
		}
	}

	command := exec.Command("git", "check-ignore", "--no-index", "--quiet", "scripts/new-source.py")
	command.Dir = ".."
	if err := command.Run(); err == nil {
		t.Fatal("untracked Python source must remain visible to repository gates")
	} else if exitError, ok := err.(*exec.ExitError); !ok || exitError.ExitCode() != 1 {
		t.Fatalf("check untracked Python source: %v", err)
	}
}

func TestLegacyLightRAGAndAGEArtifactsRemoved(t *testing.T) {
	removedPaths := []string{
		"../internal/knowledge/repository/lightrag",
		"../internal/knowledge/importer",
		"../internal/knowledge/entity/alias_plan.go",
		"../internal/knowledge/entity/graph_health.go",
		"../internal/knowledge/usecase/graph_alias.go",
		"../cmd/import-knowledge",
		"../cmd/normalize-knowledge-graph",
		"lightrag",
		"docker-compose.lightrag.yml",
		"check-lightrag-local.sh",
		"check-lightrag-compose.sh",
		"check-lightrag-milvus.sh",
		"check-lightrag-fence.sh",
		"check-lightrag-live.sh",
		"check-lightrag-lifecycle.sh",
		"lightrag-bootstrap-empty.sh",
		"lightrag-contract-hash.sh",
		"lightrag-up.sh",
		"check_lightrag_compose.go",
		"postgres",
		"render.app-only.example.yaml",
	}
	for _, p := range removedPaths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("legacy artifact %q must be removed (stat err=%v)", p, err)
		}
	}
}
