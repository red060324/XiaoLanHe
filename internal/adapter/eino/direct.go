package einoadapter

import (
	"errors"
	"io"
	"strings"

	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/usecase"
)

const emptyReply = "您好，请再说具体一点，我好帮您。"

type directStream struct {
	stream               *schema.StreamReader[*schema.Message]
	model                string
	suffix               string
	suffixFn             func(string) string
	renumberer           *usecase.CitationRenumberer
	stripOrphanCitations bool
	pendingBracket       string
	full                 strings.Builder
	emit                 bool
	wrote                bool
	flushed              bool
}

func (s *directStream) Recv() (string, error) {
	for {
		message, err := s.stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				if s.stripOrphanCitations && s.pendingBracket != "" {
					tail := orphanCitationPattern.ReplaceAllString(s.pendingBracket, "")
					s.pendingBracket = ""
					if tail != "" {
						s.wrote = true
						s.full.WriteString(tail)
						return tail, nil
					}
				}
				if s.renumberer != nil && !s.flushed {
					s.flushed = true
					tail := s.renumberer.Flush()
					if tail != "" {
						s.wrote = true
						s.full.WriteString(tail)
						return tail, nil
					}
				}
				if !s.emit {
					suffix := s.suffix
					if s.suffixFn != nil {
						suffix = s.suffixFn(s.full.String())
					}
					if !s.wrote || suffix != "" {
						s.emit = true
						if !s.wrote {
							return emptyReply + suffix, nil
						}
						return suffix, nil
					}
				}
			}
			return "", err
		}
		if message.Content != "" {
			chunk := message.Content
			if s.renumberer != nil {
				chunk = s.renumberer.Push(chunk)
				if chunk == "" {
					continue
				}
			} else if s.stripOrphanCitations {
				combined := s.pendingBracket + chunk
				s.pendingBracket = ""
				if openIdx := strings.LastIndexByte(combined, '['); openIdx >= 0 && strings.IndexByte(combined[openIdx:], ']') < 0 && len(combined)-openIdx <= 12 {
					s.pendingBracket = combined[openIdx:]
					combined = combined[:openIdx]
				}
				chunk = orphanCitationPattern.ReplaceAllString(combined, "")
				if chunk == "" {
					continue
				}
			}
			s.wrote = true
			s.full.WriteString(chunk)
			return chunk, nil
		}
	}
}

func (s *directStream) Close()        { s.stream.Close() }
func (s *directStream) Model() string { return s.model }

func (s *directStream) Citations() []usecase.Citation {
	if s.renumberer == nil {
		return nil
	}
	return s.renumberer.Citations()
}
