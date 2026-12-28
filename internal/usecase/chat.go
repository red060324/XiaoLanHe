package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

type ConversationStore interface {
	FindOrCreateSession(context.Context, string, int64) (int64, error)
	SaveMessageWithKey(context.Context, int64, string, string, string, string) error
	SaveMessageWithMetadata(ctx context.Context, sessionID int64, messageKey, role, content, model string, metadata MessageMetadata) error
	LoadContext(context.Context, int64, int) (string, error)
	SaveFeedback(ctx context.Context, in ChatFeedbackInput) error
	DeleteFeedback(ctx context.Context, sessionID, messageID string) error
	UpdateSessionTitle(ctx context.Context, sessionKey string, userID int64, title string) error
}

type ChatFeedbackInput struct {
	SessionID string
	MessageID string
	UserID    int64
	Rating    string
	Reason    string
	Comment   string
}

type TitleGenerator interface {
	GenerateTitle(ctx context.Context, message, answer string) (string, error)
}

var ErrInvalidFeedback = errors.New("invalid chat feedback")

type MemoryRefresher interface {
	Refresh(context.Context, int64) error
}

var ErrConversationForbidden = errors.New("conversation forbidden")

type Assistant interface {
	Generate(context.Context, AssistantInput) (Answer, error)
	Stream(context.Context, AssistantInput) (AnswerStream, error)
}

type AssistantInput struct {
	SessionKey       string
	Message, Context string
	UserID           int64
	DeepSearch       bool
	BypassCache      bool
	OnProgress       func(ProgressEvent)
}

type AnswerStream interface {
	Recv() (string, error)
	Close()
	Model() string
}

type CitedStream interface {
	Citations() []Citation
}

type ProgressedStream interface {
	Progress() []ProgressEvent
}

type DegradationStream interface {
	Degradation() (*bool, []string)
}

type Answer struct {
	Text           string
	Model          string
	Route          string
	Citations      []Citation
	Progress       []ProgressEvent
	Degraded       *bool
	DegradeReasons []string
}

type ChatInput struct {
	SessionID   string
	Message     string
	UserID      int64
	DeepSearch  bool
	BypassCache bool
}

type ChatResult struct {
	SessionID string
	Answer    string
	CreatedAt time.Time
	Route     string
	Citations []Citation
	Progress  []ProgressEvent
}

type ChatStream struct {
	SessionID string
	Stream    AnswerStream
	Route     string
}

type PreparedChatStream struct {
	SessionID string
	startFn   func(ctx context.Context, onProgress func(ProgressEvent)) (ChatStream, error)
}

func (p PreparedChatStream) Start(ctx context.Context, onProgress func(ProgressEvent)) (ChatStream, error) {
	return p.startFn(ctx, onProgress)
}

type Chat struct {
	store          ConversationStore
	assistant      Assistant
	now            func() time.Time
	newID          func() (string, error)
	newMessageKey  func() (string, error)
	memory         MemoryRefresher
	titleGenerator TitleGenerator
}

func (c *Chat) WithTitleGenerator(gen TitleGenerator) *Chat {
	c.titleGenerator = gen
	return c
}

func (c *Chat) GenerateTitle(ctx context.Context, sessionID string, userID int64, message, answer string) string {
	message = strings.TrimSpace(message)
	fallback := heuristicConversationTitle(message)
	if message == "" {
		return "新对话"
	}
	title := fallback
	if c.titleGenerator != nil {
		tCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if generated, err := c.titleGenerator.GenerateTitle(tCtx, message, strings.TrimSpace(answer)); err == nil {
			if cleaned := sanitizeConversationTitle(generated); cleaned != "" {
				title = cleaned
			}
		}
	}
	if sid := strings.TrimSpace(sessionID); sid != "" {
		_ = c.store.UpdateSessionTitle(ctx, sid, userID, title)
	}
	return title
}

func sanitizeConversationTitle(raw string) string {
	line := strings.TrimSpace(raw)
	if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	line = strings.TrimPrefix(line, "标题：")
	line = strings.TrimPrefix(line, "标题:")
	line = strings.TrimPrefix(line, "Title:")
	line = strings.TrimSpace(line)
	line = strings.TrimRight(line, "。！？.!?，,；;：:")
	line = strings.Trim(line, "\"'`“”‘’《》【】*# ")
	line = strings.TrimRight(line, "。！？.!?，,；;：:")
	line = strings.TrimSpace(line)
	runes := []rune(line)
	if len(runes) == 0 {
		return ""
	}
	if len(runes) > 20 {
		return strings.TrimSpace(string(runes[:20]))
	}
	return line
}

func heuristicConversationTitle(message string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(message)), " ")
	for _, prefix := range []string{"请问一下", "请问", "帮我看看", "帮我查一下", "帮我", "我想问一下", "我想问", "能告诉我", "可以介绍一下"} {
		if strings.HasPrefix(s, prefix) {
			trimmed := strings.TrimSpace(strings.TrimPrefix(s, prefix))
			if trimmed != "" {
				s = trimmed
				break
			}
		}
	}
	s = strings.TrimRight(s, "？?！!。.")
	runes := []rune(strings.TrimSpace(s))
	if len(runes) == 0 {
		return "新对话"
	}
	if len(runes) > 18 {
		return string(runes[:18]) + "…"
	}
	return string(runes)
}

func NewChat(store ConversationStore, assistant Assistant) *Chat {
	return &Chat{store: store, assistant: assistant, now: time.Now, newID: newSessionID, newMessageKey: newSessionID}
}

func (c *Chat) WithMemory(memory MemoryRefresher) *Chat {
	c.memory = memory
	return c
}

func (c *Chat) SubmitFeedback(ctx context.Context, in ChatFeedbackInput) error {
	in.SessionID = strings.TrimSpace(in.SessionID)
	in.MessageID = strings.TrimSpace(in.MessageID)
	in.Rating = strings.ToLower(strings.TrimSpace(in.Rating))
	in.Reason = strings.ToLower(strings.TrimSpace(in.Reason))
	in.Comment = strings.TrimSpace(in.Comment)

	if in.MessageID == "" || len(in.MessageID) > 64 || len(in.SessionID) > 64 {
		return ErrInvalidFeedback
	}
	if in.Rating == "none" || in.Rating == "clear" {
		return c.store.DeleteFeedback(ctx, in.SessionID, in.MessageID)
	}
	if in.Rating != "up" && in.Rating != "down" {
		return ErrInvalidFeedback
	}
	switch in.Reason {
	case "", "inaccurate", "missing_source", "bad_format", "off_topic", "other":
	default:
		in.Reason = "other"
	}
	if len([]rune(in.Comment)) > 500 {
		in.Comment = string([]rune(in.Comment)[:500])
	}
	return c.store.SaveFeedback(ctx, in)
}

func (c *Chat) Run(ctx context.Context, in ChatInput) (ChatResult, error) {
	userMessageKey, assistantMessageKey, err := c.newMessageKeys()
	if err != nil {
		return ChatResult{}, err
	}
	sessionID, sessionDBID, contextText, err := c.prepare(ctx, in, userMessageKey)
	if err != nil {
		return ChatResult{}, err
	}

	var progressMu sync.Mutex
	var progressLog []ProgressEvent
	onProgress := func(ev ProgressEvent) {
		progressMu.Lock()
		progressLog = appendProgressStep(progressLog, ev)
		progressMu.Unlock()
	}

	answer, err := c.assistant.Generate(ctx, AssistantInput{
		SessionKey:  sessionID,
		Message:     in.Message,
		Context:     contextText,
		UserID:      in.UserID,
		DeepSearch:  in.DeepSearch,
		BypassCache: in.BypassCache,
		OnProgress:  onProgress,
	})
	if err != nil {
		return ChatResult{}, fmt.Errorf("generate answer: %w", err)
	}
	progress := answer.Progress
	if len(progress) == 0 && len(progressLog) > 0 {
		progress = progressLog
	}
	degradeReasons := NormalizeDegradeReasons(answer.DegradeReasons)
	degraded := cloneBoolPtr(answer.Degraded)
	if degraded == nil && len(degradeReasons) > 0 {
		v := true
		degraded = &v
	}
	meta := MessageMetadata{
		DeepSearch:     in.DeepSearch,
		Citations:      answer.Citations,
		Progress:       progress,
		Degraded:       degraded,
		DegradeReasons: degradeReasons,
	}
	if err := saveAssistantMessage(ctx, c.store, sessionDBID, assistantMessageKey, answer.Text, answer.Model, meta); err != nil {
		return ChatResult{}, fmt.Errorf("save assistant message: %w", err)
	}
	c.refreshMemory(ctx, sessionDBID)
	return ChatResult{
		SessionID: sessionID,
		Answer:    answer.Text,
		CreatedAt: c.now(),
		Route:     answer.Route,
		Citations: answer.Citations,
		Progress:  progress,
	}, nil
}

func (c *Chat) Stream(ctx context.Context, in ChatInput) (ChatStream, error) {
	prepared, err := c.PrepareStream(ctx, in)
	if err != nil {
		return ChatStream{}, err
	}
	return prepared.Start(ctx, nil)
}

func (c *Chat) PrepareStream(ctx context.Context, in ChatInput) (PreparedChatStream, error) {
	userMessageKey, assistantMessageKey, err := c.newMessageKeys()
	if err != nil {
		return PreparedChatStream{}, err
	}
	sessionID, sessionDBID, contextText, err := c.prepare(ctx, in, userMessageKey)
	if err != nil {
		return PreparedChatStream{}, err
	}

	return PreparedChatStream{
		SessionID: sessionID,
		startFn: func(runCtx context.Context, onProgress func(ProgressEvent)) (ChatStream, error) {
			var progressMu sync.Mutex
			var progressLog []ProgressEvent
			forwardProgress := func(ev ProgressEvent) {
				progressMu.Lock()
				progressLog = appendProgressStep(progressLog, ev)
				progressMu.Unlock()
				if onProgress != nil {
					onProgress(ev)
				}
			}

			stream, err := c.assistant.Stream(runCtx, AssistantInput{
				SessionKey:  sessionID,
				Message:     in.Message,
				Context:     contextText,
				UserID:      in.UserID,
				DeepSearch:  in.DeepSearch,
				BypassCache: in.BypassCache,
				OnProgress:  forwardProgress,
			})
			if err != nil {
				return ChatStream{}, fmt.Errorf("start answer stream: %w", err)
			}
			route := ""
			if routed, ok := stream.(interface{ Route() string }); ok {
				route = routed.Route()
			}
			progressMu.Lock()
			capturedProgress := append([]ProgressEvent(nil), progressLog...)
			progressMu.Unlock()
			if ps, ok := stream.(ProgressedStream); ok && len(capturedProgress) == 0 {
				capturedProgress = ps.Progress()
			}
			return ChatStream{
				SessionID: sessionID,
				Route:     route,
				Stream: &persistingStream{
					AnswerStream: stream,
					ctx:          runCtx,
					store:        c.store,
					sessionDBID:  sessionDBID,
					messageKey:   assistantMessageKey,
					memory:       c.memory,
					deepSearch:   in.DeepSearch,
					progress:     capturedProgress,
				},
			}, nil
		},
	}, nil
}

func appendProgressStep(steps []ProgressEvent, ev ProgressEvent) []ProgressEvent {
	if ev.StepID != "" {
		for i := range steps {
			if steps[i].StepID == ev.StepID {
				steps[i] = ev
				return steps
			}
		}
	}
	return append(steps, ev)
}

func saveAssistantMessage(
	ctx context.Context,
	store ConversationStore,
	sessionDBID int64,
	messageKey, content, model string,
	meta MessageMetadata,
) error {
	meta.DegradeReasons = NormalizeDegradeReasons(meta.DegradeReasons)
	hasMeta := meta.DeepSearch || len(meta.Citations) > 0 || len(meta.Progress) > 0 || meta.Degraded != nil || len(meta.DegradeReasons) > 0
	if hasMeta {
		return store.SaveMessageWithMetadata(ctx, sessionDBID, messageKey, "assistant", content, model, meta)
	}
	return store.SaveMessageWithKey(ctx, sessionDBID, messageKey, "assistant", content, model)
}

func cloneBoolPtr(v *bool) *bool {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func (c *Chat) refreshMemory(ctx context.Context, sessionID int64) {
	if c.memory == nil {
		return
	}
	if err := c.memory.Refresh(ctx, sessionID); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		// Summary refresh is best-effort and must never turn a successful answer into an error.
	}
}

func (c *Chat) prepare(ctx context.Context, in ChatInput, userMessageKey string) (string, int64, string, error) {
	sessionID := in.SessionID
	if strings.TrimSpace(sessionID) == "" {
		var err error
		sessionID, err = c.newID()
		if err != nil {
			return "", 0, "", fmt.Errorf("create session id: %w", err)
		}
	}
	sessionDBID, err := c.store.FindOrCreateSession(ctx, sessionID, in.UserID)
	if err != nil {
		return "", 0, "", fmt.Errorf("find or create session: %w", err)
	}
	contextText, err := c.store.LoadContext(ctx, sessionDBID, 40)
	if err != nil {
		return "", 0, "", fmt.Errorf("load conversation context: %w", err)
	}
	if err := c.store.SaveMessageWithKey(ctx, sessionDBID, userMessageKey, "user", in.Message, ""); err != nil {
		return "", 0, "", fmt.Errorf("save user message: %w", err)
	}
	return sessionID, sessionDBID, contextText, nil
}

type persistingStream struct {
	AnswerStream
	ctx         context.Context
	store       ConversationStore
	sessionDBID int64
	messageKey  string
	answer      []byte
	done        bool
	memory      MemoryRefresher
	deepSearch  bool
	progress    []ProgressEvent
}

func (s *persistingStream) Citations() []Citation {
	if cs, ok := s.AnswerStream.(CitedStream); ok {
		return cs.Citations()
	}
	return nil
}

func (s *persistingStream) Progress() []ProgressEvent {
	return append([]ProgressEvent(nil), s.progress...)
}

func (s *persistingStream) Recv() (string, error) {
	chunk, err := s.AnswerStream.Recv()
	if err == nil {
		s.answer = append(s.answer, chunk...)
		return chunk, nil
	}
	if !errors.Is(err, io.EOF) || s.done {
		return "", err
	}
	var degraded *bool
	var degradeReasons []string
	if ds, ok := s.AnswerStream.(DegradationStream); ok {
		d, reasons := ds.Degradation()
		degradeReasons = NormalizeDegradeReasons(reasons)
		degraded = cloneBoolPtr(d)
		if degraded == nil && len(degradeReasons) > 0 {
			v := true
			degraded = &v
		}
	}
	meta := MessageMetadata{
		DeepSearch:     s.deepSearch,
		Citations:      s.Citations(),
		Progress:       s.progress,
		Degraded:       degraded,
		DegradeReasons: degradeReasons,
	}
	if err := saveAssistantMessage(s.ctx, s.store, s.sessionDBID, s.messageKey, string(s.answer), s.Model(), meta); err != nil {
		return "", fmt.Errorf("save streamed assistant message: %w", err)
	}
	s.done = true
	if s.memory != nil {
		_ = s.memory.Refresh(s.ctx, s.sessionDBID)
	}
	return "", io.EOF
}

func (c *Chat) newMessageKeys() (string, string, error) {
	userKey, err := c.newMessageKey()
	if err != nil {
		return "", "", fmt.Errorf("create user message key: %w", err)
	}
	assistantKey, err := c.newMessageKey()
	if err != nil {
		return "", "", fmt.Errorf("create assistant message key: %w", err)
	}
	if userKey == "" || assistantKey == "" || userKey == assistantKey {
		return "", "", errors.New("create distinct non-empty message keys")
	}
	return userKey, assistantKey, nil
}

func newSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
