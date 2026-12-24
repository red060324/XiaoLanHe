package main

import (
	"os"
	"strings"
	"testing"
)

func TestIngestSteamDefaultsWithKnowledgeDisabled(t *testing.T) {
	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if !strings.Contains(string(raw), `flag.Bool("with-knowledge", false,`) {
		t.Fatal(`cmd/ingest-steam must default --with-knowledge to false to prevent Steam hardware spec re-pollution`)
	}
}
