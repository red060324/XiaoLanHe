package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

type metadataCaptureStore struct {
	fakeStore
	savedMeta []MessageMetadata
}

func (s *metadataCaptureStore) SaveMessageWithMetadata(ctx context.Context, sessionID int64, key, role, content, model string, meta MessageMetadata) error {
	s.savedMeta = append(s.savedMeta, meta)
	return s.fakeStore.SaveMessageWithKey(ctx, sessionID, key, role, content, model)
}

type degradationFakeStream struct {
	fakeStream
	degraded *bool
	reasons  []string
}

func (s *degradationFakeStream) Degradation() (*bool, []string) {
	return cloneBoolPtr(s.degraded), append([]string(nil), s.reasons...)
}

func TestDegradationMetadataPersistenceAndNormalization(t *testing.T) {
	t.Run("NormalizeDegradeReasons filters unknown and PII values and deduplicates", func(t *testing.T) {
		got := NormalizeDegradeReasons([]string{
			DegradeReasonRetrievalPartial,
			"raw error: user secret prompt",
			DegradeReasonTriageFallback,
			DegradeReasonRetrievalPartial,
			"https://private.example/token=123",
			"",
		})
		want := []string{DegradeReasonRetrievalPartial, DegradeReasonTriageFallback}
		if !slices.Equal(got, want) {
			t.Fatalf("NormalizeDegradeReasons = %v, want %v", got, want)
		}
	})

	t.Run("T0 direct non-degraded answer serializes explicit degraded:false on sync Run", func(t *testing.T) {
		degradedFalse := false
		store := &metadataCaptureStore{fakeStore: fakeStore{sessionID: 1}}
		chat := NewChat(store, &fakeAssistant{answer: Answer{
			Text:     "你好，我是小蓝盒助手。",
			Model:    "qwen",
			Degraded: &degradedFalse,
		}})
		if _, err := chat.Run(context.Background(), ChatInput{SessionID: "s-t0", Message: "你好"}); err != nil {
			t.Fatal(err)
		}
		if len(store.savedMeta) != 1 {
			t.Fatalf("expected SaveMessageWithMetadata to be called once, got %d", len(store.savedMeta))
		}
		raw, err := json.Marshal(store.savedMeta[0])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"degraded":false`) {
			t.Fatalf("serialized metadata missing explicit degraded:false: %s", raw)
		}
		if strings.Contains(string(raw), `"degradeReasons"`) {
			t.Fatalf("unexpected degradeReasons for non-degraded answer: %s", raw)
		}
	})

	t.Run("streamed assistant message persists degraded flag and normalized reasons", func(t *testing.T) {
		degradedTrue := true
		store := &metadataCaptureStore{fakeStore: fakeStore{sessionID: 2}}
		stream := &degradationFakeStream{
			fakeStream: fakeStream{chunks: []string{"部分", "结果"}},
			degraded:   &degradedTrue,
			reasons:    []string{DegradeReasonRetrievalPartial, "untrusted_pii_error"},
		}
		chat := NewChat(store, &fakeAssistant{stream: stream})
		res, err := chat.Stream(context.Background(), ChatInput{SessionID: "s-stream", Message: "查攻略"})
		if err != nil {
			t.Fatal(err)
		}
		for {
			_, recvErr := res.Stream.Recv()
			if errors.Is(recvErr, io.EOF) {
				break
			}
			if recvErr != nil {
				t.Fatal(recvErr)
			}
		}
		if len(store.savedMeta) != 1 {
			t.Fatalf("expected 1 metadata save, got %d", len(store.savedMeta))
		}
		raw, err := json.Marshal(store.savedMeta[0])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"degraded":true`) || !strings.Contains(string(raw), `"retrieval_partial"`) || strings.Contains(string(raw), "untrusted_pii_error") {
			t.Fatalf("unexpected serialized stream metadata: %s", raw)
		}
	})

	t.Run("legacy empty metadata unmarshals cleanly with nil Degraded", func(t *testing.T) {
		var meta MessageMetadata
		if err := json.Unmarshal([]byte(`{}`), &meta); err != nil {
			t.Fatal(err)
		}
		if meta.Degraded != nil || len(meta.DegradeReasons) != 0 {
			t.Fatalf("expected nil Degraded for legacy {}, got %+v", meta)
		}
	})

	t.Run("upstream error does not persist assistant degradation metadata", func(t *testing.T) {
		store := &metadataCaptureStore{fakeStore: fakeStore{sessionID: 3}}
		chat := NewChat(store, &fakeAssistant{generateErr: errors.New("upstream unavailable")})
		if _, err := chat.Run(context.Background(), ChatInput{SessionID: "s-err", Message: "hi"}); err == nil {
			t.Fatal("expected error")
		}
		if len(store.savedMeta) != 0 {
			t.Fatalf("expected 0 assistant metadata writes on upstream error, got %d", len(store.savedMeta))
		}
	})
}
