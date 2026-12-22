package entry

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"github.com/red060324/XiaoLanHe/internal/usecase"
)

type deepSearchStubAssistant struct{}

func (deepSearchStubAssistant) Generate(_ context.Context, in usecase.AssistantInput) (usecase.Answer, error) {
	if in.OnProgress != nil && in.DeepSearch {
		in.OnProgress(usecase.ProgressEvent{
			StepID: "s1",
			Phase:  "decompose",
			Status: "done",
			Round:  0,
			Title:  "已拆解为 2 个研究子问题",
		})
	}
	return usecase.Answer{
		Text:  "进入紫云山需两次击败黑手道人 [1]。",
		Model: "test-model",
		Route: string(usecase.RouteEvidence),
		Citations: []usecase.Citation{
			{
				Index:   1,
				ID:      "ev_2",
				Source:  "web",
				Title:   "紫云山支线攻略",
				URL:     "https://www.gamersky.com/ziyun",
				Domain:  "gamersky.com",
				Snippet: "盘丝洞两次击败黑手道人后进入壁画。",
			},
		},
	}, nil
}

func (deepSearchStubAssistant) Stream(_ context.Context, in usecase.AssistantInput) (usecase.AnswerStream, error) {
	if in.OnProgress != nil && in.DeepSearch {
		in.OnProgress(usecase.ProgressEvent{
			StepID: "s1",
			Phase:  "decompose",
			Status: "done",
			Round:  0,
			Title:  "已拆解为 2 个研究子问题",
		})
		in.OnProgress(usecase.ProgressEvent{
			StepID: "s2",
			Phase:  "read_page",
			Status: "done",
			Round:  1,
			Domain: "gamersky.com",
			Title:  "精读网页正文：紫云山支线攻略",
		})
	}
	return &deepSearchCitedStream{
		chunks: []string{"进入紫云山", "需两次击败黑手道人 [1]。"},
		citations: []usecase.Citation{
			{
				Index:   1,
				ID:      "ev_2",
				Source:  "web",
				Title:   "紫云山支线攻略",
				URL:     "https://www.gamersky.com/ziyun",
				Domain:  "gamersky.com",
				Snippet: "盘丝洞两次击败黑手道人后进入壁画。",
			},
		},
	}, nil
}

type deepSearchCitedStream struct {
	chunks    []string
	idx       int
	citations []usecase.Citation
}

func (s *deepSearchCitedStream) Recv() (string, error) {
	if s.idx >= len(s.chunks) {
		return "", io.EOF
	}
	c := s.chunks[s.idx]
	s.idx++
	return c, nil
}

func (s *deepSearchCitedStream) Close()        {}
func (s *deepSearchCitedStream) Model() string { return "test-model" }
func (s *deepSearchCitedStream) Citations() []usecase.Citation {
	return s.citations
}

type metadataCapturingStore struct {
	httpStore
	mu       sync.Mutex
	lastMeta usecase.MessageMetadata
	hasMeta  bool
}

func (m *metadataCapturingStore) SaveMessageWithMetadata(
	ctx context.Context,
	sessionID int64,
	messageKey, role, content, model string,
	metadata usecase.MessageMetadata,
) error {
	m.mu.Lock()
	m.lastMeta = metadata
	m.hasMeta = true
	m.mu.Unlock()
	return m.httpStore.SaveMessageWithKey(ctx, sessionID, messageKey, role, content, model)
}

func (m *metadataCapturingStore) snapshot() (bool, usecase.MessageMetadata) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hasMeta, m.lastMeta
}

func TestHTTPDeepSearchStreamEmitsProgressCitationsAndPersistsMetadata(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	store := &metadataCapturingStore{}
	h := newHTTPWithServices(
		newHertzServer(address, server.WithListener(listener)),
		usecase.NewChat(store, deepSearchStubAssistant{}),
		nil,
		nil,
	)

	runDone := make(chan struct{})
	go func() {
		_ = h.server.Run()
		close(runDone)
	}()
	t.Cleanup(func() {
		_ = h.server.Close()
		select {
		case <-runDone:
		case <-time.After(2 * time.Second):
		}
	})

	deadline := time.Now().Add(2 * time.Second)
	for !h.server.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	reqBody := `{"sessionId":"550e8400-e29b-41d4-a716-446655440000","message":"紫云山怎么进","deepSearch":true}`
	resp, err := http.Post("http://"+address+"/api/chat/stream", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("http.Post err=%v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read SSE body: %v", err)
	}

	rawSSE := string(bodyBytes)
	if !strings.Contains(rawSSE, "event: progress\n") || !strings.Contains(rawSSE, `"phase":"read_page"`) {
		t.Fatalf("missing SSE progress event in:\n%s", rawSSE)
	}
	if !strings.Contains(rawSSE, "event: message\ndata: 进入紫云山\n\n") {
		t.Fatalf("missing SSE message chunk in:\n%s", rawSSE)
	}
	if !strings.Contains(rawSSE, "event: citations\n") || !strings.Contains(rawSSE, `"domain":"gamersky.com"`) {
		t.Fatalf("missing SSE citations event in:\n%s", rawSSE)
	}
	hasMeta, lastMeta := store.snapshot()
	if !hasMeta || !lastMeta.DeepSearch || len(lastMeta.Citations) != 1 || len(lastMeta.Progress) != 2 {
		t.Fatalf("metadata was not persisted: hasMeta=%v meta=%#v", hasMeta, lastMeta)
	}
}

func TestHTTPDeepSearchMessageReturnsCitationsAndProgress(t *testing.T) {
	store := &metadataCapturingStore{}
	h := NewHTTP(":0", usecase.NewChat(store, deepSearchStubAssistant{}))

	reqBody := `{"sessionId":"550e8400-e29b-41d4-a716-446655440000","message":"紫云山怎么进","deepSearch":true}`
	resp := ut.PerformRequest(
		h.server.Engine,
		"POST",
		"/api/chat/message",
		&ut.Body{Body: strings.NewReader(reqBody), Len: len(reqBody)},
		ut.Header{Key: "Content-Type", Value: "application/json"},
	)
	if resp.Code != 200 {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}

	var payload struct {
		Answer    string                  `json:"answer"`
		Citations []usecase.Citation      `json:"citations"`
		Progress  []usecase.ProgressEvent `json:"progress"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !strings.Contains(payload.Answer, "[1]") || len(payload.Citations) != 1 || len(payload.Progress) != 1 {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}
