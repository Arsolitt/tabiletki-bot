package bot

import (
	"context"
	"strings"

	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

const (
	historyMessageLimit = 4096
	utf16BMPLast        = 0xFFFF
	utf16BMPWidth       = 1
	utf16AstralWidth    = 2
)

// utf16Width is the number of UTF-16 code units of r: Telegram measures its
// message limits in code units, so an astral-plane rune takes two.
func utf16Width(r rune) int {
	if r > utf16BMPLast {
		return utf16AstralWidth
	}

	return utf16BMPWidth
}

func utf16Count(text string) int {
	width := 0
	for _, r := range text {
		width += utf16Width(r)
	}

	return width
}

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
		length := utf16Count(line)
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
	chunks := make([]string, 0, utf16Count(line)/historyMessageLimit+1)
	start, width := 0, 0

	for index, r := range line {
		next := utf16Width(r)
		if width+next > historyMessageLimit {
			chunks = append(chunks, line[start:index])
			start, width = index, 0
		}

		width += next
	}

	return append(chunks, line[start:])
}
