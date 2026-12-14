package usecase

import (
	"context"
	"errors"
	"testing"
)

type stubTitleGen struct {
	out string
	err error
}

func (s stubTitleGen) GenerateTitle(_ context.Context, _, _ string) (string, error) {
	return s.out, s.err
}

func TestGenerateTitleSanitizationAndFallback(t *testing.T) {
	chat := NewChat(nil, nil).WithTitleGenerator(stubTitleGen{out: "《Apex 与 PUBG 玩法对比》。\n多余说明"})
	if got := chat.GenerateTitle(context.Background(), "", 0, "apex和pubg比较", "两者都是大逃杀"); got != "Apex 与 PUBG 玩法对比" {
		t.Fatalf("got=%q, want %q", got, "Apex 与 PUBG 玩法对比")
	}

	fallbackChat := NewChat(nil, nil).WithTitleGenerator(stubTitleGen{err: errors.New("timeout")})
	if got := fallbackChat.GenerateTitle(context.Background(), "", 0, "请问一下黑神话悟空前几小时怎么玩？", ""); got != "黑神话悟空前几小时怎么玩" {
		t.Fatalf("fallback got=%q", got)
	}
}
