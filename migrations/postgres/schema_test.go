package postgresmigrations

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedPostgresMigrationsPresentAndNonEmpty(t *testing.T) {
	entries, err := fs.ReadDir(Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	var sqlFiles int
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		sqlFiles++
		body, readErr := fs.ReadFile(Files, entry.Name())
		if readErr != nil || len(strings.TrimSpace(string(body))) == 0 {
			t.Fatalf("migration %s unreadable or empty: err=%v", entry.Name(), readErr)
		}
	}
	if sqlFiles == 0 {
		t.Fatal("expected at least one embedded PostgreSQL migration")
	}
}
