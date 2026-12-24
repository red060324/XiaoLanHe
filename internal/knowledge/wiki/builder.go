package wiki

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgewebfetch "github.com/red060324/XiaoLanHe/internal/knowledge/repository/webfetch"
)

const (
	BundleVersion     = "xlh-wiki-corpus-v1"
	MaxDocumentRunes  = 10_000
	defaultUserAgent  = "XiaoLanHeWikiCorpusBuilder/1.0 (+https://github.com/red060324/XiaoLanHe)"
	maxWikiRespBytes  = int64(4 << 20)
	maxDeleteRetries  = 8
	defaultRetryDelay = 1500 * time.Millisecond
)

type DocumentEntry struct {
	GameCode     string `json:"gameCode"`
	GameName     string `json:"gameName"`
	Title        string `json:"title"`
	SourceType   string `json:"sourceType"`
	SourceURL    string `json:"sourceUrl"`
	RegionCode   string `json:"regionCode"`
	PatchVersion string `json:"patchVersion,omitempty"`
	ContentText  string `json:"contentText"`
}

type Bundle struct {
	Version     string          `json:"version"`
	GeneratedAt string          `json:"generatedAt"`
	Translated  bool            `json:"translated"`
	Documents   []DocumentEntry `json:"documents"`
}

type Translator interface {
	TranslateToChinese(ctx context.Context, spec PageSpec, englishMarkdown string) (string, error)
}

type LightRAGAdminAPI interface {
	Create(ctx context.Context, sourceKey, envelope string) (entity.AcceptedDocument, error)
	Track(ctx context.Context, trackID string) (entity.Track, error)
	List(ctx context.Context, in entity.ListInput) (entity.DocumentList, error)
	Delete(ctx context.Context, documentID string) (entity.DeleteResult, error)
}

type ExportOptions struct {
	HTTPClient   *http.Client
	Translator   Translator
	MaxRunes     int
	RequestDelay time.Duration
}

type ExportResult struct {
	Bundle  Bundle
	Skipped []string
}

func ExportCorpus(ctx context.Context, specs []PageSpec, opts ExportOptions) (ExportResult, error) {
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	maxRunes := opts.MaxRunes
	if maxRunes <= 0 {
		maxRunes = MaxDocumentRunes
	}

	bundle := Bundle{
		Version:     BundleVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Translated:  opts.Translator != nil,
		Documents:   make([]DocumentEntry, 0, len(specs)),
	}
	var skipped []string

	for i, spec := range specs {
		if i > 0 && opts.RequestDelay > 0 {
			select {
			case <-ctx.Done():
				return ExportResult{Bundle: bundle, Skipped: skipped}, ctx.Err()
			case <-time.After(opts.RequestDelay):
			}
		}
		rawMD, err := fetchMediaWikiPage(ctx, client, spec)
		if err != nil {
			slog.Warn("skip wiki page fetch error", "game", spec.GameCode, "page", spec.Page, "error", err)
			skipped = append(skipped, spec.GameCode+"/"+spec.Page+": "+err.Error())
			continue
		}
		content := TrimMarkdownToRunes(rawMD, maxRunes)
		if opts.Translator != nil {
			translated, trErr := opts.Translator.TranslateToChinese(ctx, spec, content)
			if trErr != nil {
				slog.Warn("translate wiki page failed, falling back to cleaned source", "game", spec.GameCode, "page", spec.Page, "error", trErr)
			} else if strings.TrimSpace(translated) != "" {
				content = TrimMarkdownToRunes(translated, maxRunes)
			}
		}
		if utf8.RuneCountInString(strings.TrimSpace(content)) < 80 {
			skipped = append(skipped, spec.GameCode+"/"+spec.Page+": content too short")
			continue
		}
		bundle.Documents = append(bundle.Documents, DocumentEntry{
			GameCode:    spec.GameCode,
			GameName:    spec.GameName,
			Title:       spec.TitleZH,
			SourceType:  "wiki_guide",
			SourceURL:   strings.TrimRight(spec.WebBase, "/") + "/" + spec.Page,
			RegionCode:  "CN",
			ContentText: content,
		})
	}
	if len(bundle.Documents) == 0 {
		return ExportResult{Bundle: bundle, Skipped: skipped}, errors.New("no wiki documents exported")
	}
	return ExportResult{Bundle: bundle, Skipped: skipped}, nil
}

func fetchMediaWikiPage(ctx context.Context, client *http.Client, spec PageSpec) (string, error) {
	q := url.Values{}
	q.Set("action", "parse")
	q.Set("page", spec.Page)
	q.Set("prop", "text|displaytitle")
	q.Set("disableeditsection", "1")
	q.Set("redirects", "1")
	q.Set("format", "json")
	apiURL := spec.APIBase + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWikiRespBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(body)) > maxWikiRespBytes {
		return "", errors.New("mediawiki response exceeded 4MiB")
	}
	var payload struct {
		Parse *struct {
			Title string            `json:"title"`
			Text  map[string]string `json:"text"`
		} `json:"parse"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Parse == nil {
		return "", errors.New("invalid mediawiki parse payload")
	}
	cleaned := knowledgewebfetch.CleanMediaWikiHTML(payload.Parse.Text["*"])
	if cleaned == "" {
		return "", errors.New("empty cleaned wiki text")
	}
	return cleaned, nil
}

// TrimMarkdownToRunes trims Markdown to <= maxRunes cleanly at heading or
// paragraph boundaries so LightRAG never sees split mid-word entity names.
func TrimMarkdownToRunes(text string, maxRunes int) string {
	trimmed := strings.TrimSpace(text)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	cut := string(runes[:maxRunes])
	if idx := strings.LastIndex(cut, "\n## "); idx > len(cut)*6/10 {
		return strings.TrimSpace(cut[:idx])
	}
	if idx := strings.LastIndex(cut, "\n\n"); idx > len(cut)*7/10 {
		return strings.TrimSpace(cut[:idx])
	}
	if idx := strings.LastIndex(cut, "\n"); idx > len(cut)*8/10 {
		return strings.TrimSpace(cut[:idx])
	}
	return strings.TrimSpace(cut)
}

// OpenAICompatibleTranslator converts cleaned English MediaWiki prose into
// concise Simplified Chinese Markdown enforcing per-game canonical glossaries.
type OpenAICompatibleTranslator struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

func (t *OpenAICompatibleTranslator) TranslateToChinese(ctx context.Context, spec PageSpec, englishMarkdown string) (string, error) {
	if t == nil || strings.TrimSpace(t.BaseURL) == "" || strings.TrimSpace(t.APIKey) == "" || strings.TrimSpace(t.Model) == "" {
		return "", errors.New("translator configuration incomplete")
	}
	client := t.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	endpoint := strings.TrimRight(strings.TrimSpace(t.BaseURL), "/") + "/chat/completions"
	sysPrompt := `你是游戏知识图谱语料编纂专家。请将输入的英文游戏 Wiki 资料整理为结构清晰、信息高密度的简体中文 Markdown 攻略文档（用于知识图谱实体与关系抽取）：
1. 严格忠实于原文，保留所有具体 Boss、角色、职业、技能、法术、武器、护符、义体、遗物、数值、阶段触发条件与克制关系，严禁编造原文没有的内容。
2. 严格遵循给定的【固定术语表】统一实体命名，核心专有名词采用「中文规范名（English Name）」格式以便中英检索对齐。
3. 剔除导航栏、花絮、版本历史流水账、无意义图片占位符，绝不包含 PC 硬件配置、价格促销或网址链接。
4. 使用清晰的 ## / ### 章节标题和项目符号列表，正文控制在 2500~5500 汉字，直接输出 Markdown 正文，不要附加解释。`
	userPrompt := fmt.Sprintf("【目标游戏】%s（gameCode=%s）\n【文档标题】%s\n【固定术语表】\n- %s\n\n【英文 Wiki 清洗原文】\n%s",
		spec.GameName,
		spec.GameCode,
		spec.TitleZH,
		strings.Join(spec.Glossary, "\n- "),
		TrimMarkdownToRunes(englishMarkdown, 14_000),
	)
	reqBody := map[string]any{
		"model":       t.Model,
		"temperature": 0.1,
		"messages": []map[string]string{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	raw, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(t.APIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("translator HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", errors.New("invalid translator response")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

// IsLegacyNoiseDocument identifies legacy opaque-hash Steam boilerplate and
// promo announcement documents that should be pruned during graph rebuild,
// while protecting new xlh-g-* documents and admin-authored game-less guides.
func IsLegacyNoiseDocument(doc entity.Document) bool {
	sk := strings.TrimSpace(doc.SourceKey)
	if !entity.IsManagedSource(sk) {
		return false
	}
	if strings.HasPrefix(sk, "xlh-g-") || strings.HasPrefix(sk, "xlh-legacy-") {
		return false
	}
	srcType := strings.ToLower(strings.TrimSpace(doc.SourceType))
	if srcType == "steam_guide" || srcType == "patch_notes" {
		return true
	}
	if strings.Contains(doc.Title, "官方玩法设定与硬件配置百科") || strings.Contains(doc.Title, "官方更新公告") {
		return true
	}
	return false
}

type PruneReport struct {
	Matched []string `json:"matched"`
	Deleted int      `json:"deleted"`
	DryRun  bool     `json:"dryRun"`
}

func PruneLegacyNoise(ctx context.Context, client LightRAGAdminAPI, dryRun bool, retryDelay time.Duration) (PruneReport, error) {
	if retryDelay <= 0 {
		retryDelay = defaultRetryDelay
	}
	// 1. Collect all matching document IDs across all pages BEFORE deleting so
	// pagination offsets never shift mid-loop.
	var targets []entity.Document
	for page := 1; ; page++ {
		res, err := client.List(ctx, entity.ListInput{
			Page:          page,
			PageSize:      100,
			SortField:     "documentId",
			SortDirection: "asc",
		})
		if err != nil {
			return PruneReport{}, fmt.Errorf("list documents page %d: %w", page, err)
		}
		for _, doc := range res.Items {
			if IsLegacyNoiseDocument(doc) {
				targets = append(targets, doc)
			}
		}
		if page >= res.TotalPages || len(res.Items) == 0 {
			break
		}
	}

	report := PruneReport{
		Matched: make([]string, 0, len(targets)),
		DryRun:  dryRun,
	}
	for _, doc := range targets {
		report.Matched = append(report.Matched, doc.DocumentID)
	}
	if dryRun || len(targets) == 0 {
		return report, nil
	}

	// 2. Serially delete each target with bounded backoff retry on ErrConflict (LightRAG busy).
	for _, doc := range targets {
		var delErr error
		delay := retryDelay
		for attempt := 0; attempt < maxDeleteRetries; attempt++ {
			_, delErr = client.Delete(ctx, doc.DocumentID)
			if delErr == nil {
				break
			}
			if errors.Is(delErr, entity.ErrNotFound) {
				delErr = nil
				break
			}
			if !errors.Is(delErr, entity.ErrConflict) {
				return report, fmt.Errorf("delete legacy doc %s: %w", doc.DocumentID, delErr)
			}
			select {
			case <-ctx.Done():
				return report, ctx.Err()
			case <-time.After(delay):
			}
			if delay < 10*time.Second {
				delay = delay * 3 / 2
			}
		}
		if delErr != nil {
			return report, fmt.Errorf("delete legacy doc %s exhausted retries: %w", doc.DocumentID, delErr)
		}
		report.Deleted++
		// Wait briefly for LightRAG async deletion pipeline before submitting next delete.
		select {
		case <-ctx.Done():
			return report, ctx.Err()
		case <-time.After(retryDelay):
		}
	}
	return report, nil
}

type ImportOptions struct {
	PruneLegacy  bool
	DryRun       bool
	DocTimeout   time.Duration
	PollInterval time.Duration
	DocDelay     time.Duration
	RetryDelay   time.Duration
}

type ImportReport struct {
	Prune     *PruneReport `json:"prune,omitempty"`
	Total     int          `json:"total"`
	Imported  int          `json:"imported"`
	Replayed  int          `json:"replayed"`
	Failed    int          `json:"failed"`
	FailedIDs []string     `json:"failedItems,omitempty"`
}

func ImportBundle(ctx context.Context, client LightRAGAdminAPI, bundle Bundle, opts ImportOptions) (ImportReport, error) {
	if len(bundle.Documents) == 0 {
		return ImportReport{}, errors.New("bundle contains 0 documents")
	}
	if opts.DocTimeout <= 0 {
		opts.DocTimeout = 180 * time.Second
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 2 * time.Second
	}
	if opts.RetryDelay <= 0 {
		opts.RetryDelay = defaultRetryDelay
	}

	// Pre-validate every document before touching LightRAG so bad bundles fail fast.
	type preparedDoc struct {
		entry     DocumentEntry
		sourceKey string
		envelope  string
	}
	prepared := make([]preparedDoc, 0, len(bundle.Documents))
	for i, d := range bundle.Documents {
		_, sk, env, err := entity.NormalizeDraft(entity.DocumentDraft{
			SourceType:   d.SourceType,
			Title:        d.Title,
			SourceURL:    d.SourceURL,
			GameCode:     d.GameCode,
			RegionCode:   d.RegionCode,
			PatchVersion: d.PatchVersion,
			ContentText:  d.ContentText,
		})
		if err != nil {
			return ImportReport{}, fmt.Errorf("validate bundle doc[%d] (%s): %w", i, d.Title, err)
		}
		prepared = append(prepared, preparedDoc{entry: d, sourceKey: sk, envelope: env})
	}

	report := ImportReport{Total: len(prepared)}
	if opts.PruneLegacy {
		pr, err := PruneLegacyNoise(ctx, client, opts.DryRun, opts.RetryDelay)
		report.Prune = &pr
		if err != nil {
			return report, err
		}
	}
	if opts.DryRun {
		return report, nil
	}

	for i, item := range prepared {
		if i > 0 && opts.DocDelay > 0 {
			select {
			case <-ctx.Done():
				return report, ctx.Err()
			case <-time.After(opts.DocDelay):
			}
		}
		var (
			accepted  entity.AcceptedDocument
			createErr error
		)
		delay := opts.RetryDelay
		for attempt := 0; attempt < maxDeleteRetries; attempt++ {
			accepted, createErr = client.Create(ctx, item.sourceKey, item.envelope)
			if createErr == nil || !errors.Is(createErr, entity.ErrConflict) {
				break
			}
			select {
			case <-ctx.Done():
				return report, ctx.Err()
			case <-time.After(delay):
			}
			if delay < 10*time.Second {
				delay = delay * 3 / 2
			}
		}
		if createErr != nil {
			report.Failed++
			report.FailedIDs = append(report.FailedIDs, item.entry.GameCode+"/"+item.entry.Title+": "+createErr.Error())
			continue
		}
		if accepted.Replayed {
			report.Replayed++
		}
		if accepted.TrackID != "" {
			if err := waitTrackTerminal(ctx, client, accepted.TrackID, opts.DocTimeout, opts.PollInterval); err != nil {
				report.Failed++
				report.FailedIDs = append(report.FailedIDs, item.entry.GameCode+"/"+item.entry.Title+": "+err.Error())
				continue
			}
		}
		report.Imported++
		slog.Info("imported knowledge wiki document", "index", i+1, "total", len(prepared), "game", item.entry.GameCode, "source_key", item.sourceKey, "replayed", accepted.Replayed)
	}
	if report.Failed > 0 {
		return report, fmt.Errorf("%d of %d documents failed to index", report.Failed, report.Total)
	}
	return report, nil
}

func waitTrackTerminal(ctx context.Context, client LightRAGAdminAPI, trackID string, timeout, pollInterval time.Duration) error {
	deadlineCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		track, err := client.Track(deadlineCtx, trackID)
		if err == nil && len(track.Documents) > 0 {
			allDone := true
			for _, d := range track.Documents {
				st := strings.ToUpper(strings.TrimSpace(d.Status))
				if st == "FAILED" {
					return fmt.Errorf("lightrag indexing failed for track %s", trackID)
				}
				if st != "PROCESSED" {
					allDone = false
				}
			}
			if allDone {
				return nil
			}
		} else if err != nil && !errors.Is(err, entity.ErrNotFound) {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				return err
			}
		}
		select {
		case <-deadlineCtx.Done():
			return deadlineCtx.Err()
		case <-time.After(pollInterval):
		}
	}
}
