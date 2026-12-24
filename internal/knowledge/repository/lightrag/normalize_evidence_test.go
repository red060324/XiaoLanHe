package lightrag

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeEvidencePreservesKindQuotasAndPatchMetadata(t *testing.T) {
	data := queryData{}
	for i := 0; i < 30; i++ {
		data.Chunks = append(data.Chunks, map[string]any{
			"content":       fmt.Sprintf("chunk content %d", i),
			"file_path":     "xlh-legacy-42.txt",
			"patch_version": "1.12",
			"patch_status":  "verified",
		})
	}
	for i := 0; i < 10; i++ {
		data.Entities = append(data.Entities, map[string]any{
			"entity_name": fmt.Sprintf("Entity%d", i),
			"entity_type": "boss",
			"description": fmt.Sprintf("entity description %d", i),
			"file_path":   "xlh-legacy-42.txt",
		})
	}
	for i := 0; i < 10; i++ {
		data.Relationships = append(data.Relationships, map[string]any{
			"src_id":      fmt.Sprintf("A%d", i),
			"tgt_id":      fmt.Sprintf("B%d", i),
			"description": fmt.Sprintf("relationship description %d", i),
			"file_path":   "xlh-legacy-42.txt",
		})
	}

	items := normalizeEvidence(data)
	if len(items) != maxEvidenceItems {
		t.Fatalf("expected %d evidence items, got %d", maxEvidenceItems, len(items))
	}
	counts := map[string]int{}
	for _, item := range items {
		counts[item.Kind]++
	}
	if counts["chunk"] != 16 || counts["relationship"] != 8 || counts["entity"] != 8 {
		t.Fatalf("unexpected kind distribution: %+v", counts)
	}
	if items[0].Attributes["patch_version"] != "1.12" || items[0].Attributes["patch_status"] != "verified" {
		t.Fatalf("expected patch metadata preserved, got %+v", items[0].Attributes)
	}
}

func TestManagedSourceSEPMultiDocAndContentSummaryMetadata(t *testing.T) {
	k1 := "xlh-g-elden-ring-" + strings.Repeat("a", 64) + ".txt"
	k2 := "xlh-g-elden-ring-" + strings.Repeat("b", 64) + ".txt"
	if got := managedSource(k1 + "<SEP>" + k2 + "<SEP>../evil.txt"); got != k1+"<SEP>"+k2 {
		t.Fatalf("managedSource(<SEP>) = %q, want %q", got, k1+"<SEP>"+k2)
	}
	if got := managedSource("unmanaged.txt<SEP>../bad.txt"); got != "" {
		t.Fatalf("expected empty on unmanaged <SEP>, got %q", got)
	}

	chunks := 3
	docs, err := managedDocuments([]rawDocument{
		{
			ID:             "doc-1",
			Status:         "PROCESSED",
			CreatedAt:      "2026-12-24T00:00:00Z",
			UpdatedAt:      "2026-12-24T00:00:00Z",
			FilePath:       k1,
			ContentSummary: "XiaoLanHe-Knowledge-v1\nTitle: 艾尔登法环：玛莲妮亚 Boss 机制与流派指南\nSource-Type: wiki_guide\nGame-Code: wrong-fallback\n",
			ContentLength:  4200,
			ChunksCount:    &chunks,
		},
		{
			ID:             "doc-2",
			Status:         "PROCESSED",
			CreatedAt:      "2026-12-24T00:00:00Z",
			UpdatedAt:      "2026-12-24T00:00:00Z",
			FilePath:       "xlh-" + strings.Repeat("c", 64) + ".txt",
			ContentSummary: "XiaoLanHe-Knowledge-v1\nTitle: 赛博朋克 2077 百科\nSource-Type: steam_guide\nGame-Code: cyberpunk-2077\n",
			ContentLength:  1900,
			ChunksCount:    &chunks,
		},
	})
	if err != nil || len(docs) != 2 {
		t.Fatalf("managedDocuments got len=%d err=%v", len(docs), err)
	}
	// GameCode prefers SourceKey embedded slug over content_summary fallback.
	if docs[0].Title != "艾尔登法环：玛莲妮亚 Boss 机制与流派指南" || docs[0].SourceType != "wiki_guide" || docs[0].GameCode != "elden-ring" {
		t.Fatalf("unexpected docs[0]: %+v", docs[0])
	}
	// Legacy key falls back to content_summary Game-Code.
	if docs[1].Title != "赛博朋克 2077 百科" || docs[1].SourceType != "steam_guide" || docs[1].GameCode != "cyberpunk-2077" {
		t.Fatalf("unexpected docs[1]: %+v", docs[1])
	}
}
