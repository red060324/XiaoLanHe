package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

type cliFakeStore struct {
	sources    map[string]string
	mergeCalls int
}

func (f *cliFakeStore) GraphEntityNames(ctx context.Context) ([]string, error) {
	out := make([]string, 0, len(f.sources))
	for k := range f.sources {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}
func (f *cliFakeStore) GraphEntitySources(ctx context.Context, name string) (string, error) {
	src, ok := f.sources[name]
	if !ok {
		return "", knowledgeentity.ErrNotFound
	}
	return src, nil
}
func (f *cliFakeStore) PipelineBusy(ctx context.Context) (bool, error) { return false, nil }
func (f *cliFakeStore) MergeGraphEntities(ctx context.Context, sources []string, target string) error {
	f.mergeCalls++
	for _, s := range sources {
		delete(f.sources, s)
	}
	return nil
}

func TestNormalizeCLI(t *testing.T) {
	newStore := func() *cliFakeStore {
		return &cliFakeStore{
			sources: map[string]string{
				"劈棍":                   r6Src("black-myth-wukong"),
				"劈棍(Smash Stance)":     r6Src("black-myth-wukong"),
				"劈棍(Splitting Staff)":  r6Src("black-myth-wukong"),
				"玛莲妮亚(Malenia)":        r6Src("elden-ring"),
				"玛莲妮亚(Malenia, Blade)": r6Src("elden-ring"),
			},
		}
	}

	t.Run("default dry-run loads no embedded overrides and performs zero writes", func(t *testing.T) {
		store := newStore()
		var out, errBuf bytes.Buffer
		code := run(context.Background(), []string{"--read-delay=0"}, strings.NewReader(""), &out, &errBuf,
			func(_, _ time.Duration) (knowledgeuc.GraphAliasStore, error) { return store, nil })
		if code != 0 || store.mergeCalls != 0 {
			t.Fatalf("code=%d merges=%d stderr=%s", code, store.mergeCalls, errBuf.String())
		}
		var plan knowledgeentity.GraphAliasPlan
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatalf("unmarshal plan: %v\n%s", err, out.String())
		}
		// 劈棍 must remain in ReviewGroups when --overrides is omitted.
		if len(plan.Merges) != 1 || len(plan.ReviewGroups) != 1 || plan.ReviewGroups[0].Base != "劈棍" {
			t.Fatalf("expected 1 merge (Malenia) and 1 review (劈棍), got %+v", plan)
		}
	})

	t.Run("apply without expect-plan fails with exit 2 and zero writes", func(t *testing.T) {
		store := newStore()
		var out, errBuf bytes.Buffer
		code := run(context.Background(), []string{"--apply"}, strings.NewReader(""), &out, &errBuf,
			func(_, _ time.Duration) (knowledgeuc.GraphAliasStore, error) { return store, nil })
		if code != 2 || store.mergeCalls != 0 {
			t.Fatalf("want code=2 merges=0, got code=%d merges=%d", code, store.mergeCalls)
		}
	})

	t.Run("overrides=embedded, file path, stdin (-), and bad file error", func(t *testing.T) {
		customJSON := `{"version":1,"groups":[{"game":"black-myth-wukong","names":["劈棍","劈棍(Smash Stance)","劈棍(Splitting Staff)"],"merges":[{"target":"劈棍","sources":["劈棍(Smash Stance)","劈棍(Splitting Staff)"]}]}]}`

		// stdin '-'
		store := newStore()
		var out, errBuf bytes.Buffer
		code := run(context.Background(), []string{"--overrides=-", "--read-delay=0"}, strings.NewReader(customJSON), &out, &errBuf,
			func(_, _ time.Duration) (knowledgeuc.GraphAliasStore, error) { return store, nil })
		if code != 0 || store.mergeCalls != 0 {
			t.Fatalf("stdin preview failed: code=%d stderr=%s", code, errBuf.String())
		}
		var plan knowledgeentity.GraphAliasPlan
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}
		if len(plan.Merges) != 2 || len(plan.ReviewGroups) != 0 {
			t.Fatalf("stdin overrides expected 2 merges / 0 review, got %+v", plan)
		}

		// file path + apply with matching digest
		tmp := filepath.Join(t.TempDir(), "ov.json")
		if err := os.WriteFile(tmp, []byte(customJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		code = run(context.Background(), []string{"--apply", "--expect-plan=" + plan.PlanDigest, "--overrides=" + tmp, "--read-delay=0", "--merge-delay=0"},
			strings.NewReader(""), &out, &errBuf,
			func(_, _ time.Duration) (knowledgeuc.GraphAliasStore, error) { return store, nil })
		if code != 0 || store.mergeCalls != 2 {
			t.Fatalf("apply with file overrides failed: code=%d merges=%d stderr=%s", code, store.mergeCalls, errBuf.String())
		}

		// embedded overrides parses cleanly
		out.Reset()
		errBuf.Reset()
		code = run(context.Background(), []string{"--overrides=embedded", "--read-delay=0"}, strings.NewReader(""), &out, &errBuf,
			func(_, _ time.Duration) (knowledgeuc.GraphAliasStore, error) { return newStore(), nil })
		if code != 0 {
			t.Fatalf("embedded preview failed: code=%d stderr=%s", code, errBuf.String())
		}

		// bad file -> exit 2, zero writes
		storeBad := newStore()
		out.Reset()
		errBuf.Reset()
		code = run(context.Background(), []string{"--overrides=/nonexistent/overrides.json"}, strings.NewReader(""), &out, &errBuf,
			func(_, _ time.Duration) (knowledgeuc.GraphAliasStore, error) { return storeBad, nil })
		if code != 2 || storeBad.mergeCalls != 0 {
			t.Fatalf("bad file want code=2 merges=0, got code=%d merges=%d", code, storeBad.mergeCalls)
		}
	})
}
