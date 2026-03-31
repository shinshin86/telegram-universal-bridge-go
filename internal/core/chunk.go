package core

import (
	"errors"
	"strings"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func ChunkText(text string, limit int, mode types.ChunkMode) ([]string, error) {
	if limit < 1 {
		return nil, errors.New("limit must be >= 1")
	}
	if len(text) <= limit {
		return []string{text}, nil
	}

	chunks := make([]string, 0)
	rest := text

	for len(rest) > limit {
		cut := limit

		if mode == types.ChunkModeNewline {
			search := rest[:limit+1]
			paragraph := strings.LastIndex(search, "\n\n")
			line := strings.LastIndex(search, "\n")
			space := strings.LastIndex(search, " ")

			switch {
			case paragraph > limit/2:
				cut = paragraph
			case line > limit/2:
				cut = line
			case space > 0:
				cut = space
			}
		}

		chunks = append(chunks, rest[:cut])
		rest = strings.TrimLeft(rest[cut:], "\n")
	}

	if rest != "" {
		chunks = append(chunks, rest)
	}

	return chunks, nil
}
