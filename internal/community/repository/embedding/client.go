package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
)

const (
	DefaultModel      = "text-embedding-v3"
	DefaultDimensions = 1024
	DefaultTimeout    = 5 * time.Second
)

type Config struct {
	BaseURL    string
	APIKey     string
	Model      string
	Dimensions int
	Timeout    time.Duration
}

type Client struct {
	baseURL    string
	apiKey     string
	model      string
	dimensions int
	httpClient *http.Client
}

func NewClient(cfg Config) *Client {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	apiKey := strings.TrimSpace(cfg.APIKey)
	if baseURL == "" || apiKey == "" {
		return nil
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = DefaultModel
	}
	dims := cfg.Dimensions
	if dims <= 0 {
		dims = DefaultDimensions
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Client{
		baseURL:    baseURL,
		apiKey:     apiKey,
		model:      model,
		dimensions: dims,
		httpClient: &http.Client{Timeout: timeout},
	}
}

type embedRequest struct {
	Model      string `json:"model"`
	Input      string `json:"input"`
	Dimensions int    `json:"dimensions,omitempty"`
}

type embedResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	if c == nil {
		return nil, errors.New("embedding client not configured")
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, errors.New("empty embedding input")
	}
	payload, err := json.Marshal(embedRequest{
		Model:      c.model,
		Input:      trimmed,
		Dimensions: c.dimensions,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embedding request status %d", resp.StatusCode)
	}
	var parsed embedResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Data) == 0 || len(parsed.Data[0].Embedding) == 0 {
		return nil, errors.New("embedding response empty")
	}
	vec := entity.NormalizeVector(parsed.Data[0].Embedding)
	if len(vec) == 0 {
		return nil, errors.New("embedding zero norm")
	}
	return vec, nil
}

// PostEmbeddingStore is the minimal callback interface used by AsyncWorker to persist vectors.
type PostEmbeddingStore interface {
	GetPostForEmbedding(ctx context.Context, postID int64) (string, error)
	UpdatePostEmbedding(ctx context.Context, postID int64, vec []float32) error
}

// AsyncWorker processes post embedding updates off the request hot path with a bounded queue.
type AsyncWorker struct {
	client *Client
	store  PostEmbeddingStore
	queue  chan int64
	stopCh chan struct{}
	once   sync.Once
	wg     sync.WaitGroup
}

func NewAsyncWorker(client *Client, store PostEmbeddingStore, queueSize int) *AsyncWorker {
	if client == nil || store == nil {
		return nil
	}
	if queueSize <= 0 {
		queueSize = 128
	}
	w := &AsyncWorker{
		client: client,
		store:  store,
		queue:  make(chan int64, queueSize),
		stopCh: make(chan struct{}),
	}
	w.wg.Add(1)
	go w.loop()
	return w
}

func (w *AsyncWorker) Enqueue(postID int64) {
	if w == nil || postID <= 0 {
		return
	}
	select {
	case w.queue <- postID:
	default:
		slog.Warn("community embedding queue full, dropping post", "post_id", postID)
	}
}

func (w *AsyncWorker) Stop() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		close(w.stopCh)
	})
	w.wg.Wait()
}

func (w *AsyncWorker) loop() {
	defer w.wg.Done()
	for {
		select {
		case <-w.stopCh:
			return
		case postID := <-w.queue:
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			text, err := w.store.GetPostForEmbedding(ctx, postID)
			if err != nil || strings.TrimSpace(text) == "" {
				cancel()
				continue
			}
			vec, err := w.client.Embed(ctx, text)
			if err != nil {
				slog.Warn("community post embedding failed", "post_id", postID, "error", err)
				cancel()
				continue
			}
			if err := w.store.UpdatePostEmbedding(ctx, postID, vec); err != nil {
				slog.Warn("community post embedding persist failed", "post_id", postID, "error", err)
			}
			cancel()
		}
	}
}
