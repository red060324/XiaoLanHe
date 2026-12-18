package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestWorkflowSeparatesChecksFromRelease(t *testing.T) {
	files, err := filepath.Glob("../.github/workflows/*.y*ml")
	if err != nil || len(files) != 1 || filepath.Base(files[0]) != "deploy-ecs.yml" {
		t.Fatalf("expected one ECS workflow, got %v (%v)", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		On          map[string]struct{ Branches []string }
		Permissions map[string]string
		Concurrency struct {
			Group  string
			Cancel string `yaml:"cancel-in-progress"`
		}
		Jobs map[string]struct {
			Needs string
			If    string
			Steps []struct {
				Run  string
				Uses string
				With map[string]string
			}
		}
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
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
	checkout, checks := false, false
	for _, step := range verify.Steps {
		if strings.HasPrefix(step.Uses, "actions/checkout@") && step.With["fetch-depth"] == "0" {
			checkout = true
		}
		if strings.Contains(step.Run, `make pr-check BASE_REF="$base"`) {
			checks = true
		}
	}
	if !checkout || !checks {
		t.Fatal("checks require complete history and an explicit baseline")
	}
	var raw struct{ Jobs map[string]any }
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	checkConfig, err := yaml.Marshal(raw.Jobs["verify"])
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"secrets.", "docker/", "ssh-action", "integration-live", "continue-on-error"} {
		if strings.Contains(string(checkConfig), forbidden) {
			t.Errorf("unexpected %s in checks", forbidden)
		}
	}
	build, deploy := w.Jobs["build-and-push"], w.Jobs["deploy-ecs"]
	const release = "github.ref == 'refs/heads/master' && (github.event_name == 'push' || github.event_name == 'workflow_dispatch')"
	if build.Needs != "verify" || build.If != release || deploy.Needs != "build-and-push" || deploy.If != "" {
		t.Fatal("only successful master releases may build and deploy")
	}
}
