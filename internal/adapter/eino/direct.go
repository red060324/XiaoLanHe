package einoadapter

import (
	"errors"
	"io"
	"strings"

	"github.com/cloudwego/eino/schema"
)

const emptyReply = "您好，请再说具体一点，我好帮您。"

type directStream struct {
	stream   *schema.StreamReader[*schema.Message]
	model    string
	suffix   string
	suffixFn func(string) string
	full     strings.Builder
	emit     bool
	wrote    bool
}

func (s *directStream) Recv() (string, error) {
	for {
		message, err := s.stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) && !s.emit {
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
			return "", err
		}
		if message.Content != "" {
			s.wrote = true
			s.full.WriteString(message.Content)
			return message.Content, nil
		}
	}
}

func (s *directStream) Close()        { s.stream.Close() }
func (s *directStream) Model() string { return s.model }
