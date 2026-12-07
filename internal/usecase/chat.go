package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

type ConversationStore interface {
	FindOrCreateSession(context.Context, string, int64) (int64, error)
	SaveMessageWithKey(context.Context, int64, string, string, string, string) error
	LoadContext(context.Context, int64, int) (string, error)
}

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
}

type AnswerStream interface {
	Recv() (string, error)
	Close()
	Model() string
}

type Answer struct {
	Text  string
	Model string
	Route string
}

type ChatInput struct {
	SessionID string
	Message   string
	UserID    int64
}

type ChatResult struct {
	SessionID string
	Answer    string
	CreatedAt time.Time
	Route     string
}

type ChatStream struct {
	SessionID string
	Stream    AnswerStream
	Route     string
}

type Chat struct {
	store         ConversationStore
	assistant     Assistant
	now           func() time.Time
	newID         func() (string, error)
	newMessageKey func() (string, error)
	memory        MemoryRefresher
}

func NewChat(store ConversationStore, assistant Assistant) *Chat {
	return &Chat{store: store, assistant: assistant, now: time.Now, newID: newSessionID, newMessageKey: newSessionID}
}

func (c *Chat) WithMemory(memory MemoryRefresher) *Chat {
	c.memory = memory
	return c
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

	answer, err := c.assistant.Generate(ctx, AssistantInput{SessionKey: sessionID, Message: in.Message, Context: contextText, UserID: in.UserID})
	if err != nil {
		return ChatResult{}, fmt.Errorf("generate answer: %w", err)
	}
	if err := c.store.SaveMessageWithKey(ctx, sessionDBID, assistantMessageKey, "assistant", answer.Text, answer.Model); err != nil {
		return ChatResult{}, fmt.Errorf("save assistant message: %w", err)
	}
	c.refreshMemory(ctx, sessionDBID)
	return ChatResult{SessionID: sessionID, Answer: answer.Text, CreatedAt: c.now(), Route: answer.Route}, nil
}

func (c *Chat) Stream(ctx context.Context, in ChatInput) (ChatStream, error) {
	userMessageKey, assistantMessageKey, err := c.newMessageKeys()
	if err != nil {
		return ChatStream{}, err
	}
	sessionID, sessionDBID, contextText, err := c.prepare(ctx, in, userMessageKey)
	if err != nil {
		return ChatStream{}, err
	}

	stream, err := c.assistant.Stream(ctx, AssistantInput{SessionKey: sessionID, Message: in.Message, Context: contextText, UserID: in.UserID})
	if err != nil {
		return ChatStream{}, fmt.Errorf("start answer stream: %w", err)
	}
	route := ""
	if routed, ok := stream.(interface{ Route() string }); ok {
		route = routed.Route()
	}
	return ChatStream{
		SessionID: sessionID,
		Route:     route,
		Stream: &persistingStream{
			AnswerStream: stream,
			ctx:          ctx,
			store:        c.store,
			sessionDBID:  sessionDBID,
			messageKey:   assistantMessageKey,
			memory:       c.memory,
		},
	}, nil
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
	if err := s.store.SaveMessageWithKey(s.ctx, s.sessionDBID, s.messageKey, "assistant", string(s.answer), s.Model()); err != nil {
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
