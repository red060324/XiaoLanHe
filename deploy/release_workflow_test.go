package main

import (
	"bytes"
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
	raw := string(data)
	if strings.Contains(raw, "${XLH_GRAPHITI_API_KEY:?") {
		t.Fatal("XLH_GRAPHITI_API_KEY must not use :? required interpolation in docker-compose.ecs-2g.yml so auto-deploy config check succeeds before Graphiti cutover")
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
		"lightrag":  "512m",
		"falkordb":  "200m",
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
	}
	xlh := compose.Services["xiaolanhe"]
	if len(xlh.Ports) != 1 || xlh.Ports[0] != "${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088" {
		t.Fatalf("unexpected xiaolanhe ports: %v", xlh.Ports)
	}
	if _, hasLightRAGDep := xlh.DependsOn["lightrag"]; hasLightRAGDep {
		t.Fatal("xiaolanhe must not hard-depend on lightrag so cold-switch to Graphiti does not break compose")
	}
	fk := compose.Services["falkordb"]
	if len(fk.Profiles) != 1 || fk.Profiles[0] != "graphiti" {
		t.Fatalf("falkordb must use profile [graphiti], got %v", fk.Profiles)
	}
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
	if len(gr.Profiles) != 1 || gr.Profiles[0] != "graphiti" {
		t.Fatalf("graphiti must use profile [graphiti], got %v", gr.Profiles)
	}
	if len(gr.Ports) != 1 || gr.Ports[0] != "127.0.0.1:9622:9622" {
		t.Fatalf("graphiti must bind loopback only: %v", gr.Ports)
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

	// Non-deploy paths: docs, specs, Makefile, env example
	p1, h1 := commitChange("docs/guidance/notes.md", "doc\n")
	if got := evalScript("push", p1, h1); got != "false" {
		t.Fatalf("docs-only push = %q, want false", got)
	}
	if got := evalScript("workflow_dispatch", p1, h1); got != "true" {
		t.Fatalf("workflow_dispatch on docs commit = %q, want true", got)
	}
	if got := evalScript("pull_request", p1, h1); got != "false" {
		t.Fatalf("pull_request = %q, want false", got)
	}
	if got := evalScript("push", "0000000000000000000000000000000000000000", h1); got != "true" {
		t.Fatalf("all-zero PUSH_BASE = %q, want true (fail-open)", got)
	}
	if got := evalScript("push", "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", h1); got != "true" {
		t.Fatalf("unreachable PUSH_BASE = %q, want true (fail-open)", got)
	}

	p2, h2 := commitChange("specs/20261224-test/spec.md", "spec\n")
	if got := evalScript("push", p2, h2); got != "false" {
		t.Fatalf("specs-only push = %q, want false", got)
	}

	// Deploy-triggering paths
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
	if !strings.HasPrefix(scpStep.Uses, "appleboy/scp-action@") ||
		scpStep.With["source"] != "deploy/docker-compose.ecs-2g.yml" ||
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
	for _, forbidden := range []string{"prune -a", "prune --all", "> deploy/ecs-2g.env", ">> deploy/ecs-2g.env", "mv deploy/ecs-2g.env"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("deploy script must not contain %q", forbidden)
		}
	}
	if !strings.Contains(script, "up -d --no-build --no-deps xiaolanhe") {
		t.Fatal("deploy script must keep --no-build --no-deps")
	}

	scriptFile := filepath.Join(t.TempDir(), "deploy.sh")
	if err := os.WriteFile(scriptFile, []byte("#!/usr/bin/env bash\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", scriptFile).CombinedOutput(); err != nil {
		t.Fatalf("bash -n on inline deploy script failed: %v\n%s", err, out)
	}

	const (
		vpcReg    = "crpi-test-vpc.cn-hangzhou.personal.cr.aliyuncs.com"
		repoName  = "red-1/xiaolanhe"
		validDig  = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		curImgID  = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		oldImgID1 = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		oldImgID2 = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		otherID   = "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
		oldComp   = "services:\n  xiaolanhe:\n    ports: ['80:8088']\n"
		newComp   = "services:\n  xiaolanhe:\n    ports: ['127.0.0.1:8088:8088']\n"
	)

	type scenarioOpts struct {
		digest           string
		containerImgID   string
		curlOK           bool
		configOK         bool
		imagesOut        string
		stageDirOverride string
		omitStagedFile   bool
	}

	runScenario := func(t *testing.T, opts scenarioOpts) (string, string, string, string, error) {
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

		stageDir := opts.stageDirOverride
		if stageDir == "" {
			var err error
			stageDir, err = os.MkdirTemp("/tmp", "xlh-compose-sync-test-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(stageDir) })
			if !opts.omitStagedFile {
				if err := os.WriteFile(filepath.Join(stageDir, "docker-compose.ecs-2g.yml"), []byte(newComp), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}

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
      echo "$STUB_EXPECTED_ID"
    elif [ "${2:-}" = "prune" ]; then
      echo "pruned"
    fi
    ;;
  tag)
    ;;
  compose)
    if printf '%s\n' "$*" | grep -q ' config --quiet'; then
      if [ "$STUB_CONFIG_OK" != "1" ]; then
        echo "invalid compose config" >&2
        exit 1
      fi
    elif printf '%s\n' "$*" | grep -q ' ps '; then
      echo "cid-xiaolanhe-1"
    elif printf '%s\n' "$*" | grep -q ' port xiaolanhe 8088'; then
      echo "127.0.0.1:8088"
    elif printf '%s\n' "$*" | grep -q ' logs '; then
      echo "STUB_CONTAINER_LOG_LINE_50"
    fi
    ;;
  inspect)
    echo "$STUB_CONTAINER_IMG_ID"
    ;;
  images)
    printf '%s' "$STUB_IMAGES_OUT"
    ;;
  rmi)
    ;;
esac
`
		curlStub := "#!/usr/bin/env bash\nexit " + map[bool]string{true: "0", false: "22"}[opts.curlOK] + "\n"
		if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte(dockerStub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte(curlStub), 0o755); err != nil {
			t.Fatal(err)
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
			"XLH_HEALTH_ATTEMPTS=2",
			"XLH_HEALTH_INTERVAL=0",
			"STUB_LOG="+logFile,
			"STUB_EXPECTED_ID="+curImgID,
			"STUB_CONTAINER_IMG_ID="+opts.containerImgID,
			"STUB_CONFIG_OK="+map[bool]string{true: "1", false: "0"}[opts.configOK],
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
		// .next staging artifact must never remain behind.
		if _, statErr := os.Stat(filepath.Join(deploySub, ".docker-compose.ecs-2g.yml.next")); !os.IsNotExist(statErr) {
			t.Fatalf("expected .docker-compose.ecs-2g.yml.next cleaned up, statErr=%v", statErr)
		}
		afterComp, _ := os.ReadFile(composeFile)
		logBytes, _ := os.ReadFile(logFile)
		return string(out), string(logBytes), string(afterComp), stageDir, err
	}

	t.Run("success_validates_atomically_syncs_compose_and_cleans_only_stale_xiaolanhe_tags", func(t *testing.T) {
		mixedImages := strings.Join([]string{
			vpcReg + "/" + repoName + ":latest " + curImgID,
			vpcReg + "/" + repoName + ":<none> " + oldImgID1,
			vpcReg + "/" + repoName + ":oldsha1 " + oldImgID1,
			vpcReg + "/" + repoName + ":oldsha2 " + oldImgID2,
			"postgres:17 " + otherID,
			"redis:7.4-alpine " + otherID,
			"lightrag:ecs " + otherID,
			"searxng/searxng:latest " + otherID,
			"caddy:2-alpine " + otherID,
			vpcReg + "/red-1/kirastream-api:latest " + otherID,
		}, "\n") + "\n"

		out, logStr, afterComp, stageDir, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: curImgID, curlOK: true, configOK: true, imagesOut: mixedImages,
		})
		if err != nil {
			t.Fatalf("expected success, got %v\nout=%s\nlog=%s", err, out, logStr)
		}
		if afterComp != newComp {
			t.Fatalf("expected compose updated atomically to newComp, got:\n%s", afterComp)
		}
		if _, statErr := os.Stat(stageDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected stage dir %s removed by trap, statErr=%v", stageDir, statErr)
		}
		const wantConfigCmd = "docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet"
		cfgIdx := strings.Index(logStr, wantConfigCmd)
		pullIdx := strings.Index(logStr, "docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml pull xiaolanhe")
		upIdx := strings.Index(logStr, "docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps xiaolanhe")
		if cfgIdx < 0 || pullIdx < 0 || upIdx < 0 || !(cfgIdx < pullIdx && pullIdx < upIdx) {
			t.Fatalf("expected config --quiet before pull and up, got log:\n%s", logStr)
		}
		if !strings.Contains(out, "synced deploy/docker-compose.ecs-2g.yml") || !strings.Contains(out, "127.0.0.1:8088") {
			t.Fatalf("expected synced and port output in stdout, got:\n%s", out)
		}
		if !strings.Contains(logStr, "docker tag "+vpcReg+"/"+repoName+"@"+validDig+" "+vpcReg+"/"+repoName+":latest") {
			t.Fatalf("missing :latest retag in log:\n%s", logStr)
		}
		if !strings.Contains(logStr, "docker rmi "+vpcReg+"/"+repoName+":oldsha1") || !strings.Contains(logStr, "docker rmi "+vpcReg+"/"+repoName+":oldsha2") {
			t.Fatalf("expected stale xiaolanhe tags removed, got:\n%s", logStr)
		}
		for _, protected := range []string{
			"docker rmi " + vpcReg + "/" + repoName + ":latest",
			"docker rmi " + vpcReg + "/" + repoName + ":<none>",
			"docker rmi postgres:17",
			"docker rmi redis:7.4-alpine",
			"docker rmi lightrag:ecs",
			"docker rmi searxng/searxng:latest",
			"docker rmi caddy:2-alpine",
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

	t.Run("success_with_no_stale_tags_skips_rmi_cleanly", func(t *testing.T) {
		onlyCurrent := vpcReg + "/" + repoName + ":latest " + curImgID + "\n"
		out, logStr, afterComp, _, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: curImgID, curlOK: true, configOK: true, imagesOut: onlyCurrent,
		})
		if err != nil {
			t.Fatalf("expected clean skip when no stale tags exist, got %v\nout=%s", err, out)
		}
		if afterComp != newComp {
			t.Fatalf("expected compose updated, got:\n%s", afterComp)
		}
		if strings.Contains(logStr, "docker rmi ") {
			t.Fatalf("unexpected docker rmi when no stale tags exist:\n%s", logStr)
		}
	})

	t.Run("invalid_stage_dir_fails_without_deleting_non_allowlisted_dir", func(t *testing.T) {
		nonAllowlisted := t.TempDir()
		canary := filepath.Join(nonAllowlisted, "keep.txt")
		if err := os.WriteFile(canary, []byte("precious"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, logStr, afterComp, _, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: curImgID, curlOK: true, configOK: true, stageDirOverride: nonAllowlisted,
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
		for _, forbidden := range []string{"pull xiaolanhe", "up -d", "docker rmi", "docker image prune"} {
			if strings.Contains(logStr, forbidden) {
				t.Fatalf("must not run %q on invalid stage dir:\n%s", forbidden, logStr)
			}
		}
	})

	t.Run("missing_staged_compose_preserves_existing_compose_and_skips_deploy", func(t *testing.T) {
		out, logStr, afterComp, stageDir, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: curImgID, curlOK: true, configOK: true, omitStagedFile: true,
		})
		if err == nil {
			t.Fatalf("expected failure when staged compose missing, out=%s", out)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain untouched when staged file is missing")
		}
		if _, statErr := os.Stat(stageDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected empty stage dir cleaned up on exit, statErr=%v", statErr)
		}
		for _, forbidden := range []string{"pull xiaolanhe", "up -d", "docker rmi", "docker image prune"} {
			if strings.Contains(logStr, forbidden) {
				t.Fatalf("must not run %q when staged file missing:\n%s", forbidden, logStr)
			}
		}
	})

	t.Run("invalid_compose_config_preserves_existing_compose_and_skips_deploy", func(t *testing.T) {
		out, logStr, afterComp, stageDir, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: curImgID, curlOK: true, configOK: false,
		})
		if err == nil {
			t.Fatalf("expected failure when docker compose config --quiet fails, out=%s", out)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain byte-identical when config validation fails")
		}
		if _, statErr := os.Stat(stageDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected stage dir cleaned up on config failure, statErr=%v", statErr)
		}
		for _, forbidden := range []string{"pull xiaolanhe", "up -d", "docker rmi", "docker image prune"} {
			if strings.Contains(logStr, forbidden) {
				t.Fatalf("must not run %q when config validation fails:\n%s", forbidden, logStr)
			}
		}
	})

	t.Run("invalid_digest_fails_fast_without_docker_calls", func(t *testing.T) {
		out, logStr, afterComp, _, err := runScenario(t, scenarioOpts{
			digest: "not-a-digest", containerImgID: curImgID, curlOK: true, configOK: true,
		})
		if err == nil {
			t.Fatalf("expected failure on invalid digest, out=%s", out)
		}
		if afterComp != oldComp {
			t.Fatalf("existing compose must remain untouched on invalid digest")
		}
		if strings.Contains(logStr, "docker rmi") || strings.Contains(logStr, "docker image prune") {
			t.Fatalf("must not prune on invalid digest:\n%s", logStr)
		}
	})

	t.Run("healthcheck_timeout_prints_logs_and_skips_cleanup", func(t *testing.T) {
		stale := vpcReg + "/" + repoName + ":oldsha1 " + oldImgID1 + "\n"
		out, logStr, _, _, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: curImgID, curlOK: false, configOK: true, imagesOut: stale,
		})
		if err == nil {
			t.Fatalf("expected failure on health timeout, out=%s", out)
		}
		if !strings.Contains(out, "STUB_CONTAINER_LOG_LINE_50") {
			t.Fatalf("expected container tail logs on timeout, got:\n%s", out)
		}
		if strings.Contains(logStr, "docker rmi") || strings.Contains(logStr, "docker image prune") {
			t.Fatalf("must skip image cleanup when healthcheck fails:\n%s", logStr)
		}
	})

	t.Run("image_id_mismatch_prints_logs_and_skips_cleanup", func(t *testing.T) {
		stale := vpcReg + "/" + repoName + ":oldsha1 " + oldImgID1 + "\n"
		out, logStr, _, _, err := runScenario(t, scenarioOpts{
			digest: validDig, containerImgID: oldImgID1, curlOK: true, configOK: true, imagesOut: stale,
		})
		if err == nil {
			t.Fatalf("expected failure on running container image mismatch, out=%s", out)
		}
		if !strings.Contains(out, "STUB_CONTAINER_LOG_LINE_50") {
			t.Fatalf("expected container tail logs on image mismatch, got:\n%s", out)
		}
		if strings.Contains(logStr, "docker rmi") || strings.Contains(logStr, "docker image prune") {
			t.Fatalf("must skip image cleanup when image verification fails:\n%s", logStr)
		}
	})
}
