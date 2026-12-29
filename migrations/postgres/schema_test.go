package postgresmigrations

import (
	"io/fs"
	"sort"
	"strings"
	"testing"
)

func TestEmbeddedPostgresMigrationsPresentAndNonEmpty(t *testing.T) {
	entries, err := fs.ReadDir(Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".down.sql") {
			t.Fatalf("forbidden rollback migration embedded in migrations/postgres: %s", entry.Name())
		}
		names = append(names, entry.Name())
		body, readErr := fs.ReadFile(Files, entry.Name())
		if readErr != nil || len(strings.TrimSpace(string(body))) == 0 {
			t.Fatalf("migration %s unreadable or empty: err=%v", entry.Name(), readErr)
		}
	}
	if len(names) == 0 {
		t.Fatal("expected at least one embedded PostgreSQL migration")
	}
	sort.Strings(names)
	idx006, idx007, idx008, idx009 := -1, -1, -1, -1
	for i, name := range names {
		switch name {
		case "006_admin_eval.sql":
			idx006 = i
		case "007_knowledge_graphiti_store.sql":
			idx007 = i
		case "008_ai_quota.sql":
			idx008 = i
		case "009_community_governance.sql":
			idx009 = i
		}
	}
	if idx006 < 0 || idx007 < 0 || idx007 <= idx006 {
		t.Fatalf("expected 007_knowledge_graphiti_store.sql sorted strictly after 006_admin_eval.sql, got order=%v", names)
	}
	if idx008 < 0 || idx009 < 0 || idx009 <= idx008 {
		t.Fatalf("expected 009_community_governance.sql sorted strictly after 008_ai_quota.sql, got order=%v", names)
	}
}
