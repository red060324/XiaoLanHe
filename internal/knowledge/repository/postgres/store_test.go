package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	postgresmigrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestBuildExactSearchSQL(t *testing.T) {
	t.Run("game scoped query enforces game_code filter and GIN overlap", func(t *testing.T) {
		sql, limitIdx := buildExactSearchSQL("slay-the-spire", []string{"中毒", "催化剂"})
		if !strings.Contains(sql, "e.search_tokens && $1::text[]") {
			t.Fatalf("missing GIN overlap predicate: %s", sql)
		}
		if !strings.Contains(sql, "d.game_code = $2") {
			t.Fatalf("missing game_code hard filter: %s", sql)
		}
		if !strings.Contains(sql, "e.content ILIKE $3") || !strings.Contains(sql, "e.content ILIKE $4") {
			t.Fatalf("missing raw term ILIKE bonuses: %s", sql)
		}
		if !strings.Contains(sql, "PARTITION BY document_id") {
			t.Fatalf("missing per-document diversity window: %s", sql)
		}
		if limitIdx != 5 || !strings.Contains(sql, "LIMIT $5") {
			t.Fatalf("unexpected limit placeholder idx=%d sql=%s", limitIdx, sql)
		}
	})

	t.Run("unscoped query omits game_code predicate", func(t *testing.T) {
		sql, limitIdx := buildExactSearchSQL("", []string{"Sandevistan"})
		if strings.Contains(sql, "d.game_code =") {
			t.Fatalf("unscoped query should not hard-filter game_code: %s", sql)
		}
		if limitIdx != 3 || !strings.Contains(sql, "LIMIT $3") {
			t.Fatalf("unexpected limit placeholder idx=%d sql=%s", limitIdx, sql)
		}
	})
}

func TestListSortAllowlist(t *testing.T) {
	cases := map[string]string{
		"createdAt":  "created_at",
		"documentId": "id",
		"sourceKey":  "source_key",
		"updatedAt":  "updated_at",
		"DROP TABLE": "updated_at",
	}
	for in, want := range cases {
		if got := listSortColumn(in); got != want {
			t.Fatalf("listSortColumn(%q)=%q want %q", in, got, want)
		}
	}
	if got := listSortDirection("asc"); got != "ASC" {
		t.Fatalf("want ASC got %q", got)
	}
	if got := listSortDirection("invalid"); got != "DESC" {
		t.Fatalf("want DESC got %q", got)
	}
}

func TestCountDocumentsByStatusIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	// Apply migration 007 (idempotent IF NOT EXISTS) so isolated test DBs work cleanly.
	raw007, err := postgresmigrations.Files.ReadFile("007_knowledge_graphiti_store.sql")
	if err != nil {
		t.Fatalf("read 007 migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(raw007)); err != nil {
		t.Fatalf("exec 007 migration: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE TABLE knowledge_document_episodes, knowledge_documents CASCADE`); err != nil {
		t.Fatalf("truncate knowledge tables: %v", err)
	}

	store := NewStore(pool)
	// 1. Empty table -> empty map, zero error.
	emptyCounts, err := store.CountDocumentsByStatus(ctx)
	if err != nil {
		t.Fatalf("CountDocumentsByStatus empty: %v", err)
	}
	if len(emptyCounts) != 0 {
		t.Fatalf("expected empty status map, got %+v", emptyCounts)
	}

	// 2. Seed >20 rows (26 rows total) across all 4 valid statuses.
	plan := []struct {
		status string
		count  int
	}{
		{knowledgeuc.DocStatusProcessed, 17},
		{knowledgeuc.DocStatusFailed, 4},
		{knowledgeuc.DocStatusPending, 3},
		{knowledgeuc.DocStatusProcessing, 2},
	}
	seq := 0
	for _, p := range plan {
		for i := 0; i < p.count; i++ {
			seq++
			id := fmt.Sprintf("doc-cnt-%03d", seq)
			sk := fmt.Sprintf("xlh-g-demo-%03d.txt", seq)
			_, err := pool.Exec(ctx, `
				INSERT INTO knowledge_documents (
					id, source_key, game_code, group_id, source_type, title,
					content_sha256, content_text, content_length, chunks_count, status, track_id
				) VALUES ($1,$2,'demo','demo','wiki_guide',$3,$4,'body',4,1,$5,$6)
			`, id, sk, "Title "+id, strings.Repeat("a", 64), p.status, "trk-"+id)
			if err != nil {
				t.Fatalf("insert %s (%s): %v", id, p.status, err)
			}
		}
	}

	counts, err := store.CountDocumentsByStatus(ctx)
	if err != nil {
		t.Fatalf("CountDocumentsByStatus seeded: %v", err)
	}
	for _, p := range plan {
		if counts[p.status] != p.count {
			t.Fatalf("status %s count=%d, want %d (all=%+v)", p.status, counts[p.status], p.count, counts)
		}
	}
	if len(counts) != 4 {
		t.Fatalf("expected exact 4 statuses, got %+v", counts)
	}
}

func TestKnowledgeVersionIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	raw007, err := postgresmigrations.Files.ReadFile("007_knowledge_graphiti_store.sql")
	if err != nil {
		t.Fatalf("read 007 migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(raw007)); err != nil {
		t.Fatalf("exec 007 migration: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE TABLE knowledge_document_episodes, knowledge_documents CASCADE`); err != nil {
		t.Fatalf("truncate knowledge tables: %v", err)
	}

	store := NewStore(pool)
	// 1. Empty table must return zero fingerprint without NULL scan error.
	vEmpty, err := store.KnowledgeVersion(ctx)
	if err != nil {
		t.Fatalf("KnowledgeVersion empty: %v", err)
	}
	if vEmpty != "0:0:0000000000000000" {
		t.Fatalf("unexpected empty version: %q", vEmpty)
	}

	// 2. PENDING / PROCESSING / FAILED rows MUST NOT change KnowledgeVersion.
	insertDoc := func(id, sha, status string) {
		t.Helper()
		_, err := pool.Exec(ctx, `
			INSERT INTO knowledge_documents(
				id, source_key, game_code, group_id, source_type, title,
				content_sha256, content_text, content_length, chunks_count, status, track_id
			) VALUES ($1, $2, 'demo', 'game_demo', 'guide', $3, $4, 'body', 4, 1, $5, 'trk-1')
		`, id, "xlh-g-demo-"+id+".txt", id, sha, status)
		if err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}
	sha1 := strings.Repeat("1", 64)
	sha2 := strings.Repeat("2", 64)
	sha3 := strings.Repeat("3", 64)
	insertDoc("doc-pend", sha1, knowledgeuc.DocStatusPending)
	insertDoc("doc-proc", sha2, knowledgeuc.DocStatusProcessing)
	insertDoc("doc-fail", sha3, knowledgeuc.DocStatusFailed)
	vUnprocessed, err := store.KnowledgeVersion(ctx)
	if err != nil || vUnprocessed != vEmpty {
		t.Fatalf("unprocessed statuses must not thrash version: got=%q want=%q err=%v", vUnprocessed, vEmpty, err)
	}

	// 3. Finalizing doc-1 to PROCESSED changes fingerprint.
	if err := store.FinalizeDocumentStatus(ctx, "doc-pend", knowledgeuc.DocStatusProcessed, ""); err != nil {
		t.Fatalf("finalize doc-pend: %v", err)
	}
	v1, err := store.KnowledgeVersion(ctx)
	if err != nil || v1 == vEmpty || !strings.HasPrefix(v1, "1:") {
		t.Fatalf("expected PROCESSED count=1 version, got %q err=%v", v1, err)
	}

	// 4. Adding doc-2 PROCESSED changes fingerprint.
	if err := store.FinalizeDocumentStatus(ctx, "doc-proc", knowledgeuc.DocStatusProcessed, ""); err != nil {
		t.Fatalf("finalize doc-proc: %v", err)
	}
	v2, err := store.KnowledgeVersion(ctx)
	if err != nil || v2 == v1 || !strings.HasPrefix(v2, "2:") {
		t.Fatalf("expected PROCESSED count=2 version, got %q err=%v", v2, err)
	}

	// 5. Replacing doc-pend with doc-fail (same count=2, distinct content_sha256/id) changes BIT_XOR even if updated_at is backdated!
	if err := store.DeleteDocument(ctx, "doc-pend"); err != nil {
		t.Fatalf("delete doc-pend: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE knowledge_documents
		SET status = 'PROCESSED', updated_at = NOW() - INTERVAL '1 hour'
		WHERE id = 'doc-fail'
	`); err != nil {
		t.Fatalf("promote backdated doc-fail: %v", err)
	}
	vReplaced, err := store.KnowledgeVersion(ctx)
	if err != nil || vReplaced == v2 || !strings.HasPrefix(vReplaced, "2:") {
		t.Fatalf("XOR fingerprint must distinguish swapped doc set even with backdated timestamp: v2=%q vReplaced=%q err=%v", v2, vReplaced, err)
	}
}
