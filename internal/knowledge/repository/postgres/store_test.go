package postgres

import (
	"strings"
	"testing"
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
