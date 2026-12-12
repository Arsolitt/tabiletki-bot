package bot

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const (
	splitTestLines = 200

	historyTestMeds         = 12
	historyTestDoses        = 2
	historyTestMorning      = 9
	historyTestEvening      = 21
	historyTestNameFmt      = "Препарат номер %02d"
	historyTestClockFmt     = "09:00 — Препарат номер %02d: принято"
	historyTestAdherenceFmt = "Препарат номер %02d: 100%% (%d из %d)"
	historyTestDays         = historyDays * historyTestDoses
)

func TestSplitMessageKeepsLinesIntact(t *testing.T) {
	short := "Приёмы за последние 7 дней\n\n09:00 — Аторвастатин: принято"
	if parts := splitMessage(short); len(parts) != 1 || parts[0] != short {
		t.Fatalf("split of a short text = %q, want one part equal to the text", parts)
	}

	lines := make([]string, 0, splitTestLines)
	for index := range splitTestLines {
		lines = append(lines, fmt.Sprintf("%03d — Препарат номер %02d: принято", index, index))
	}

	text := strings.Join(lines, lineSeparator)
	parts := splitMessage(text)

	if len(parts) < 2 {
		t.Fatalf("split into %d parts, want more than one", len(parts))
	}

	for _, part := range parts {
		if runes := utf8.RuneCountInString(part); runes > historyMessageLimit {
			t.Fatalf("part of %d runes exceeds the limit of %d", runes, historyMessageLimit)
		}
	}

	if joined := strings.Join(parts, lineSeparator); joined != text {
		t.Fatalf("split of %d bytes joins into %d bytes, want the original text", len(text), len(joined))
	}

	for _, line := range lines {
		holders := 0
		for _, part := range parts {
			if strings.Contains(part, line) {
				holders++
			}
		}

		if holders != 1 {
			t.Fatalf("line %q lands in %d parts, want exactly one", line, holders)
		}
	}
}

func TestSplitMessageCutsOverlongLine(t *testing.T) {
	line := strings.Repeat("щ", historyMessageLimit+100)
	parts := splitMessage(line)

	if len(parts) != 2 {
		t.Fatalf("split of an overlong line into %d parts, want 2", len(parts))
	}

	for _, part := range parts {
		if !utf8.ValidString(part) {
			t.Fatalf("part %q cuts a rune in half", part)
		}

		if runes := utf8.RuneCountInString(part); runes > historyMessageLimit {
			t.Fatalf("part of %d runes exceeds the limit of %d", runes, historyMessageLimit)
		}
	}

	if joined := strings.Join(parts, ""); joined != line {
		t.Fatalf(
			"parts join into %d runes, want %d runes of the original line",
			utf8.RuneCountInString(joined),
			utf8.RuneCountInString(line),
		)
	}
}

func TestSplitMessageCountsUTF16Units(t *testing.T) {
	emoji := "😀"

	exact := strings.Repeat(emoji, historyMessageLimit/2)
	if units := testUTF16Units(exact); units != historyMessageLimit {
		t.Fatalf(
			"test line of %d emoji has %d UTF-16 code units, want %d",
			historyMessageLimit/2, units, historyMessageLimit,
		)
	}

	if parts := splitMessage(exact); len(parts) != 1 || parts[0] != exact {
		t.Fatalf("split of a line of exactly %d UTF-16 code units = %q, want it whole", historyMessageLimit, parts)
	}

	over := exact + emoji
	parts := splitMessage(over)
	if len(parts) != 2 {
		t.Fatalf("split of a line of %d UTF-16 code units into %d parts, want 2", testUTF16Units(over), len(parts))
	}

	if units := testUTF16Units(parts[0]); units != historyMessageLimit {
		t.Fatalf("first part of %d UTF-16 code units, want %d", units, historyMessageLimit)
	}

	if parts[1] != emoji {
		t.Fatalf("second part = %q, want the emoji that crossed the boundary", parts[1])
	}

	if joined := strings.Join(parts, ""); joined != over {
		t.Fatalf("parts join into %d UTF-16 code units, want %d", testUTF16Units(joined), testUTF16Units(over))
	}

	line := strings.Repeat(emoji, historyMessageLimit/4)
	text := strings.Join([]string{line, line}, lineSeparator)
	parts = splitMessage(text)

	if len(parts) != 2 {
		t.Fatalf("split of two %d-unit emoji lines into %d parts, want 2",
			testUTF16Units(line), len(parts))
	}

	for _, part := range parts {
		if units := testUTF16Units(part); units > historyMessageLimit {
			t.Fatalf("part of %d UTF-16 code units exceeds the limit of %d", units, historyMessageLimit)
		}
	}

	if joined := strings.Join(parts, lineSeparator); joined != text {
		t.Fatalf("split of %d UTF-16 code units joins into %d, want the original text",
			testUTF16Units(text), testUTF16Units(joined))
	}
}

func testUTF16Units(text string) int {
	return len(utf16.Encode([]rune(text)))
}

func TestHistorySentInParts(t *testing.T) {
	tb := newTestBot(t)
	ctx := context.Background()
	text := seedLongHistory(t, tb)

	want := []string{
		fmt.Sprintf(historyTestClockFmt, 1),
		fmt.Sprintf(historyTestAdherenceFmt, 12, historyTestDays, historyTestDays),
	}

	if runes := utf8.RuneCountInString(text); runes <= historyMessageLimit {
		t.Fatalf(
			"history of %d runes fits the limit of %d, so the defect is not reproduced",
			runes,
			historyMessageLimit,
		)
	}

	if err := tb.Bot.sendHistory(ctx, tb.ChatID, text); err != nil {
		t.Fatalf("send history: %v", err)
	}

	sent := tb.Sent()
	if len(sent) < 2 {
		t.Fatalf("history delivered in %d messages, want more than one", len(sent))
	}

	texts := make([]string, 0, len(sent))
	for _, message := range sent {
		if runes := utf8.RuneCountInString(message.Text); runes > historyMessageLimit {
			t.Fatalf("message of %d runes exceeds the limit of %d", runes, historyMessageLimit)
		}

		if len(message.Reply) == 0 {
			t.Fatalf("history part of %d runes carries no menu keyboard", utf8.RuneCountInString(message.Text))
		}

		texts = append(texts, message.Text)
	}

	joined := strings.Join(texts, lineSeparator)
	if joined != text {
		t.Fatalf(
			"messages join into %d runes, want the %d runes of history",
			utf8.RuneCountInString(joined),
			utf8.RuneCountInString(text),
		)
	}

	for line, count := range lineCounts(text) {
		if got := strings.Count(joined, line); got != count {
			t.Fatalf("line %q appears %d times, want %d", line, got, count)
		}
	}

	for _, line := range want {
		if !strings.Contains(joined, line) {
			t.Fatalf("history misses %q", line)
		}
	}
}

func TestHistoryCommandSplitsALongHistory(t *testing.T) {
	tb := newTestBot(t)
	seedLongHistory(t, tb)

	tb.Do(tb.Cmd(tb.ChatID, "/history"))

	sent := tb.Sent()
	if len(sent) < 2 {
		t.Fatalf("/history delivered %d messages, want more than one", len(sent))
	}

	for _, message := range sent {
		if runes := utf8.RuneCountInString(message.Text); runes > historyMessageLimit {
			t.Fatalf("message of %d runes exceeds the limit of %d", runes, historyMessageLimit)
		}
	}
}

func seedLongHistory(t *testing.T, tb *testBot) string {
	t.Helper()

	loc := moscow(t)
	today := domain.LocalDateIn(tb.now(), loc)

	for index := range historyTestMeds {
		med := tb.SeedMed(domain.Medication{
			Name:       fmt.Sprintf(historyTestNameFmt, index+1),
			DayPattern: domain.DayPatternEveryDay,
			Times: []domain.MedicationTime{
				{Clock: domain.LocalTime{Hour: historyTestMorning}},
				{Clock: domain.LocalTime{Hour: historyTestEvening}},
			},
		})

		for day := range historyDays {
			date := today.AddDays(-day)
			seedTakenIntake(t, tb, med.ID, date, domain.LocalTime{Hour: historyTestMorning})
			seedTakenIntake(t, tb, med.ID, date, domain.LocalTime{Hour: historyTestEvening})
		}
	}

	ctx := context.Background()
	from := today.AddDays(1 - historyDays)

	entries, err := tb.Store.History(ctx, tb.ChatID, from, today)
	if err != nil {
		t.Fatalf("load history: %v", err)
	}

	if len(entries) != historyTestMeds*historyDays*historyTestDoses {
		t.Fatalf("history entries = %d, want %d", len(entries), historyTestMeds*historyDays*historyTestDoses)
	}

	stats, err := tb.Store.Adherence(ctx, tb.ChatID, from, today)
	if err != nil {
		t.Fatalf("load adherence: %v", err)
	}

	if len(stats) != historyTestMeds {
		t.Fatalf("adherence stats = %d, want %d", len(stats), historyTestMeds)
	}

	return tb.Bot.historyText(entries, stats)
}

func lineCounts(text string) map[string]int {
	counts := make(map[string]int)

	for line := range strings.SplitSeq(text, lineSeparator) {
		if line != "" {
			counts[line]++
		}
	}

	return counts
}

func seedTakenIntake(t *testing.T, tb *testBot, medID int64, date domain.LocalDate, clock domain.LocalTime) {
	t.Helper()

	ctx := context.Background()
	now := tb.now()

	intake, err := tb.Store.EnsureIntake(ctx, domain.Intake{
		ChatID:       tb.ChatID,
		MedicationID: medID,
		LocalDate:    date,
		Clock:        clock,
		Status:       domain.IntakePending,
		ScheduledAt:  now,
	})
	if err != nil {
		t.Fatalf("ensure intake %s %s: %v", date, clock, err)
	}

	if _, err := tb.Store.CloseIntake(ctx, tb.ChatID, intake.ID, domain.IntakeTaken, now); err != nil {
		t.Fatalf("close intake %s %s: %v", date, clock, err)
	}
}
