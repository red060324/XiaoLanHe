package lightrag

import (
	"fmt"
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
