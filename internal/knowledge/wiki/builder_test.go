package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

type fakeLightRAGAdmin struct {
	docs        []entity.Document
	busyFirst   bool
	deletedIDs  []string
	createdKeys []string
	trackStatus string
	trackDelay  time.Duration
}

func (f *fakeLightRAGAdmin) List(_ context.Context, in entity.ListInput) (entity.DocumentList, error) {
	if in.Page > 1 {
		return entity.DocumentList{Page: in.Page, PageSize: in.PageSize, TotalCount: len(f.docs), TotalPages: 1}, nil
	}
	return entity.DocumentList{
		Items:      append([]entity.Document(nil), f.docs...),
		Page:       1,
		PageSize:   in.PageSize,
		TotalCount: len(f.docs),
		TotalPages: 1,
	}, nil
}

func (f *fakeLightRAGAdmin) Delete(_ context.Context, id string) (entity.DeleteResult, error) {
	if f.busyFirst {
		f.busyFirst = false
		return entity.DeleteResult{}, entity.ErrConflict
	}
	f.deletedIDs = append(f.deletedIDs, id)
	return entity.DeleteResult{DocumentID: id, Status: "deletion_started"}, nil
}

func (f *fakeLightRAGAdmin) Create(_ context.Context, sourceKey, _ string) (entity.AcceptedDocument, error) {
	f.createdKeys = append(f.createdKeys, sourceKey)
	return entity.AcceptedDocument{TrackID: "track-" + sourceKey, SourceKey: sourceKey, Status: "accepted"}, nil
}

func (f *fakeLightRAGAdmin) Track(ctx context.Context, trackID string) (entity.Track, error) {
	if f.trackDelay > 0 {
		select {
		case <-ctx.Done():
			return entity.Track{}, ctx.Err()
		case <-time.After(f.trackDelay):
		}
	}
	st := f.trackStatus
	if st == "" {
		st = "PROCESSED"
	}
	return entity.Track{
		TrackID:   trackID,
		Documents: []entity.Document{{DocumentID: "d-1", Status: st}},
	}, nil
}

func TestExportTranslateAndImportRoundTripWithSafePrune(t *testing.T) {
	// 1. DefaultPageSpecs covers 20 catalog games with 64 unique specs.
	defaults := DefaultPageSpecs()
	games := map[string]int{}
	seenPages := map[string]bool{}
	for _, s := range defaults {
		if strings.TrimSpace(s.GameCode) == "" || strings.TrimSpace(s.APIBase) == "" || strings.TrimSpace(s.Page) == "" || strings.TrimSpace(s.TitleZH) == "" {
			t.Fatalf("incomplete page spec: %+v", s)
		}
		key := s.GameCode + "::" + s.Page
		if seenPages[key] {
			t.Fatalf("duplicate page spec %q", key)
		}
		seenPages[key] = true
		games[s.GameCode]++
	}
	if len(games) != 20 || len(defaults) != 64 {
		t.Fatalf("expected 20 catalog games / 64 specs, got games=%d total=%d", len(games), len(defaults))
	}

	// 2. Local httptest MediaWiki + OpenAI-compatible translator.
	mwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"parse": map[string]any{
				"title": "Malenia",
				"text": map[string]string{
					"*": `<table class="infobox"><tr><td>Noise</td></tr></table><h2>Boss Fight</h2><p>Malenia uses Waterfowl Dance and inflicts Scarlet Rot in phase 2. Weak to Frostbite and Bleed builds.</p>`,
				},
			},
		})
	}))
	defer mwSrv.Close()

	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{
					"content": "## 玛莲妮亚（Malenia）Boss 机制\n\n- 一阶段招牌招式为水鸟乱舞，命中玩家会回复生命值。\n- 二阶段化为腐败女神并附加猩红腐败，弱冻伤与出血流派，可用仿身泪滴协助吸引仇恨。",
				}},
			},
		})
	}))
	defer llmSrv.Close()

	spec := PageSpec{
		GameCode: "elden-ring",
		GameName: "艾尔登法环",
		APIBase:  mwSrv.URL,
		WebBase:  "https://eldenring.wiki.gg/wiki/",
		Page:     "Malenia",
		TitleZH:  "《艾尔登法环》玛莲妮亚机制指南",
		Glossary: []string{"Malenia -> 玛莲妮亚（Malenia）"},
	}
	expRes, err := ExportCorpus(context.Background(), []PageSpec{spec}, ExportOptions{
		HTTPClient: mwSrv.Client(),
		Translator: &OpenAICompatibleTranslator{
			BaseURL:    llmSrv.URL,
			APIKey:     "test-key",
			Model:      "qwen-test",
			HTTPClient: llmSrv.Client(),
		},
	})
	if err != nil || len(expRes.Bundle.Documents) != 1 || !expRes.Bundle.Translated {
		t.Fatalf("ExportCorpus failed: res=%+v err=%v", expRes, err)
	}
	if !strings.Contains(expRes.Bundle.Documents[0].ContentText, "水鸟乱舞") {
		t.Fatalf("unexpected translated content: %q", expRes.Bundle.Documents[0].ContentText)
	}

	// 3. Import with --prune-legacy: retries ErrConflict(busy), deletes ONLY legacy Steam noise,
	//    preserves admin game-less general guide, new xlh-g-* doc, and unmanaged external doc.
	legacySteam1 := "xlh-" + strings.Repeat("1", 64) + ".txt"
	legacySteam2 := "xlh-" + strings.Repeat("2", 64) + ".txt"
	adminGeneral := "xlh-" + strings.Repeat("3", 64) + ".txt"
	gameScoped := "xlh-g-elden-ring-" + strings.Repeat("4", 64) + ".txt"
	fakeLR := &fakeLightRAGAdmin{
		busyFirst: true,
		docs: []entity.Document{
			{DocumentID: "old-1", SourceKey: legacySteam1, SourceType: "steam_guide", Title: "艾尔登法环 官方玩法设定与硬件配置百科"},
			{DocumentID: "old-2", SourceKey: legacySteam2, SourceType: "patch_notes", Title: "艾尔登法环 官方更新公告：Keycap"},
			{DocumentID: "keep-general", SourceKey: adminGeneral, SourceType: "guide", Title: "管理员手写跨游戏通用新手指南"},
			{DocumentID: "keep-game", SourceKey: gameScoped, SourceType: "wiki_guide", GameCode: "elden-ring", Title: "已有游戏文档"},
			{DocumentID: "keep-unmanaged", SourceKey: "external-manual.txt", SourceType: "steam_guide", Title: "非托管文件"},
		},
	}

	// Dry-run matches 2 legacy docs and performs 0 mutations.
	dryReport, err := ImportBundle(context.Background(), fakeLR, expRes.Bundle, ImportOptions{
		PruneLegacy: true,
		DryRun:      true,
		RetryDelay:  time.Millisecond,
	})
	if err != nil || dryReport.Prune == nil || len(dryReport.Prune.Matched) != 2 || dryReport.Prune.Deleted != 0 || len(fakeLR.createdKeys) != 0 {
		t.Fatalf("dry-run unexpected: %+v err=%v", dryReport, err)
	}

	// Real run retries busy(409), deletes old-1 and old-2 ONLY, then imports xlh-g-elden-ring-*.
	impReport, err := ImportBundle(context.Background(), fakeLR, expRes.Bundle, ImportOptions{
		PruneLegacy:  true,
		DocTimeout:   time.Second,
		PollInterval: time.Millisecond,
		RetryDelay:   time.Millisecond,
	})
	if err != nil || impReport.Imported != 1 || impReport.Failed != 0 || impReport.Prune == nil || impReport.Prune.Deleted != 2 {
		t.Fatalf("import report unexpected: %+v err=%v", impReport, err)
	}
	if len(fakeLR.deletedIDs) != 2 || fakeLR.deletedIDs[0] != "old-1" || fakeLR.deletedIDs[1] != "old-2" {
		t.Fatalf("unexpected deleted IDs: %v", fakeLR.deletedIDs)
	}
	if len(fakeLR.createdKeys) != 1 || !strings.HasPrefix(fakeLR.createdKeys[0], "xlh-g-elden-ring-") {
		t.Fatalf("unexpected created keys: %v", fakeLR.createdKeys)
	}

	// 4. Error negative cases: Track FAILED & timeout.
	failLR := &fakeLightRAGAdmin{trackStatus: "FAILED"}
	if _, err := ImportBundle(context.Background(), failLR, expRes.Bundle, ImportOptions{DocTimeout: time.Second, PollInterval: time.Millisecond}); err == nil {
		t.Fatal("expected error when LightRAG track reports FAILED")
	}
	slowLR := &fakeLightRAGAdmin{trackDelay: 120 * time.Millisecond}
	if _, err := ImportBundle(context.Background(), slowLR, expRes.Bundle, ImportOptions{DocTimeout: 25 * time.Millisecond, PollInterval: 5 * time.Millisecond}); !errors.Is(err, context.DeadlineExceeded) && err == nil {
		t.Fatalf("expected timeout error, got %v", err)
	}

	// 5. TrimMarkdownToRunes preserves heading boundaries.
	big := "## 第一章\n" + strings.Repeat("内容段落。", 20) + "\n## 第二章\n" + strings.Repeat("尾部内容。", 20)
	trimmed := TrimMarkdownToRunes(big, 120)
	if utf8.RuneCountInString(trimmed) > 120 || strings.Contains(trimmed, "第二章") {
		t.Fatalf("expected clean heading boundary trim, got len=%d text=%q", utf8.RuneCountInString(trimmed), trimmed)
	}
}
