package bot

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

const historyMessageLimit = 4096

func (b *Bot) sendHistory(ctx context.Context, chatID int64, text string) error {
	for _, part := range splitMessage(text) {
		if part == "" {
			continue
		}

		if _, err := b.sender.SendWithMenu(ctx, chatID, part, messages.MenuKeyboard()); err != nil {
			return err
		}
	}

	return nil
}

func splitMessage(text string) []string {
	parts := make([]string, 0, 1)
	group := make([]string, 0, historyBlocks)
	size := 0

	flush := func() {
		if len(group) == 0 {
			return
		}

		parts = append(parts, strings.Join(group, lineSeparator))
		group = group[:0]
		size = 0
	}

	for line := range strings.SplitSeq(text, lineSeparator) {
		length := utf8.RuneCountInString(line)
		if length > historyMessageLimit {
			flush()
			parts = append(parts, cutLine(line)...)

			continue
		}

		if size+len(group)+length > historyMessageLimit {
			flush()
		}

		group = append(group, line)
		size += length
	}

	flush()

	return parts
}

func cutLine(line string) []string {
	runes := []rune(line)
	chunks := make([]string, 0, len(runes)/historyMessageLimit+1)

	for len(runes) > historyMessageLimit {
		chunks = append(chunks, string(runes[:historyMessageLimit]))
		runes = runes[historyMessageLimit:]
	}

	return append(chunks, string(runes))
}
