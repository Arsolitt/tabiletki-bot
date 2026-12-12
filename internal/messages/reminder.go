package messages

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const (
	snoozeTenMinutes    = 10
	snoozeThirtyMinutes = 30
	snoozeHourMinutes   = 60
	clockLayout         = "15:04"
	doseSeparator       = " — "
	noteIndent          = "  "
	lineSeparator       = "\n"
	lineOverhead        = 2
	// Telegram counts inline button text in UTF-16 code units.
	buttonTextLimit = 64
	buttonEllipsis  = "…"
)

type ReminderTexts struct {
	HeaderEarly   string
	HeaderFinal   string
	HeaderNow     string
	HeaderOverdue string
	HeaderRepeat  string
	ItemOpen      string
	ItemTaken     string
	TakenLate     string
	ItemSkipped   string
	ItemMissed    string
	LastInCourse  string
	Empty         string
	Confirm       string
	TakeAll       string
	Snooze        string
	Skip          string
	SnoozeTen     string
	SnoozeThirty  string
	SnoozeHour    string
	Back          string
	ToastTaken    string
	ToastAllTaken string
	ToastSkipped  string
	ToastAlready  string
	ToastClosed   string
	ToastSnoozed  string
	ToastStale    string
}

func ReminderRU() ReminderTexts {
	return ReminderTexts{
		HeaderEarly:   "💊 Через %s, в %s",
		HeaderFinal:   "💊 Приём в %s (через %s)",
		HeaderNow:     "💊 Приём в %s",
		HeaderOverdue: "⏳ Просрочено на %s, приём был в %s",
		HeaderRepeat:  "⏰ Пора принимать (%s)",
		ItemOpen:      "• %s",
		ItemTaken:     "✅ %s (%s)",
		TakenLate:     " (с опозданием)",
		ItemSkipped:   emojiSkipped + " %s",
		ItemMissed:    "❌ %s",
		LastInCourse:  "Это последний приём курса.",
		Empty:         "Напоминание больше не актуально.",
		Confirm:       "✅ %s",
		TakeAll:       "✅ Принять все",
		Snooze:        "💤 Отложить",
		Skip:          skipLabel,
		SnoozeTen:     "💤 10 мин",
		SnoozeThirty:  "💤 30 мин",
		SnoozeHour:    "💤 1 ч",
		Back:          backLabel,
		ToastTaken:    "Принято",
		ToastAllTaken: "Все приняты",
		ToastSkipped:  "Пропущено",
		ToastAlready:  "Уже отмечено",
		ToastClosed:   "Этот приём уже закрыт",
		ToastSnoozed:  "Напомню через %s",
		ToastStale:    "Напоминание больше не актуально",
	}
}

func (t ReminderTexts) Header(kind domain.ReminderKind, clock domain.LocalTime, scheduledAt, now time.Time) string {
	if kind == domain.ReminderRepeat || kind == domain.ReminderSnooze {
		return fmt.Sprintf(t.HeaderRepeat, clock)
	}

	remaining := scheduledAt.Sub(now)
	if remaining > 0 {
		if kind == domain.ReminderEarly {
			return fmt.Sprintf(t.HeaderEarly, FormatInRU(ceilMinutes(remaining)), clock)
		}

		if remaining >= time.Minute {
			return fmt.Sprintf(t.HeaderFinal, clock, FormatInRU(ceilMinutes(remaining)))
		}
	}

	overdue := now.Sub(scheduledAt)
	if overdue < time.Minute {
		return fmt.Sprintf(t.HeaderNow, clock)
	}

	return fmt.Sprintf(t.HeaderOverdue, FormatInRU(ceilMinutes(overdue)), clock)
}

func (t ReminderTexts) Render(msg domain.ReminderMessage, loc *time.Location) string {
	if len(msg.Items) == 0 {
		return t.Empty
	}

	items := slices.Clone(msg.Items)
	slices.SortStableFunc(items, func(a, b domain.ReminderMessageItem) int {
		return cmp.Compare(a.Position, b.Position)
	})

	lines := make([]string, 0, len(items)+lineOverhead)
	lines = append(lines, t.Header(msg.Kind, msg.IntakeClock, msg.ScheduledAt, msg.DeliveredAt))

	lastInCourse := false

	for _, item := range items {
		lines = append(lines, t.itemLine(item, msg.ScheduledAt, loc))
		lastInCourse = lastInCourse || item.IsLastInCourse
	}

	if lastInCourse {
		lines = append(lines, t.LastInCourse)
	}

	return strings.Join(lines, lineSeparator)
}

func (t ReminderTexts) Buttons(msg domain.ReminderMessage) [][]domain.Button {
	rows := t.ConfirmRows(msg)

	open := msg.OpenItems()
	if len(open) == 0 {
		return rows
	}

	if msg.Kind == domain.ReminderEarly {
		return append(rows, []domain.Button{{Text: t.Skip, CallbackData: CBReminderSkip(msg.ID)}})
	}

	if len(open) > 1 {
		rows = append(rows, []domain.Button{{Text: t.TakeAll, CallbackData: CBReminderAll(msg.ID)}})
	}

	rows = append(rows, []domain.Button{
		{Text: t.Snooze, CallbackData: CBReminderSnooze(msg.ID)},
		{Text: t.Skip, CallbackData: CBReminderSkip(msg.ID)},
	})

	return rows
}

func (t ReminderTexts) ConfirmRows(msg domain.ReminderMessage) [][]domain.Button {
	var rows [][]domain.Button

	for _, item := range msg.Items {
		if item.IntakeStatus.IsOpen() || item.IntakeStatus == domain.IntakeMissed {
			rows = append(rows, []domain.Button{{
				Text:         t.confirmButton(item.MedName),
				CallbackData: CBReminderOK(msg.ID, item.IntakeID),
			}})
		}
	}

	return rows
}

func (t ReminderTexts) SnoozeButtons(msgID int64) [][]domain.Button {
	return [][]domain.Button{
		{
			{Text: t.SnoozeTen, CallbackData: CBReminderSnoozeFor(msgID, snoozeTenMinutes)},
			{Text: t.SnoozeThirty, CallbackData: CBReminderSnoozeFor(msgID, snoozeThirtyMinutes)},
			{Text: t.SnoozeHour, CallbackData: CBReminderSnoozeFor(msgID, snoozeHourMinutes)},
		},
		{
			{Text: t.Back, CallbackData: CBReminderBack(msgID)},
		},
	}
}

func (t ReminderTexts) confirmButton(name string) string {
	label := fmt.Sprintf(t.Confirm, name)
	if buttonUnits(label) <= buttonTextLimit {
		return label
	}

	var b strings.Builder
	b.Grow(len(label))
	units := 0

	for _, r := range label {
		width := buttonRuneUnits(r)
		// The ellipsis reserves its own code unit inside the limit.
		if units+width > buttonTextLimit-1 {
			break
		}

		b.WriteRune(r)
		units += width
	}

	b.WriteString(buttonEllipsis)

	return b.String()
}

func buttonUnits(s string) int {
	units := 0
	for _, r := range s {
		units += buttonRuneUnits(r)
	}

	return units
}

func buttonRuneUnits(r rune) int {
	if width := utf16.RuneLen(r); width > 0 {
		return width
	}

	return 1
}

func (t ReminderTexts) itemLine(item domain.ReminderMessageItem, scheduledAt time.Time, loc *time.Location) string {
	switch item.IntakeStatus {
	case domain.IntakePending, domain.IntakeNotified:
		line := fmt.Sprintf(t.ItemOpen, t.nameWithDose(item))
		if item.Note == "" {
			return line
		}

		return line + lineSeparator + noteIndent + item.Note
	case domain.IntakeTaken:
		return t.takenLine(item, scheduledAt, loc)
	case domain.IntakeSkipped:
		return fmt.Sprintf(t.ItemSkipped, t.nameWithDose(item))
	case domain.IntakeMissed:
		return fmt.Sprintf(t.ItemMissed, t.nameWithDose(item))
	}

	return ""
}

func (t ReminderTexts) takenLine(item domain.ReminderMessageItem, scheduledAt time.Time, loc *time.Location) string {
	resolved := scheduledAt
	if item.ResolvedAt != nil {
		resolved = *item.ResolvedAt
	}

	line := fmt.Sprintf(t.ItemTaken, t.nameWithDose(item), resolved.In(loc).Format(clockLayout))
	if item.TakenLate() {
		return line + t.TakenLate
	}

	return line
}

func (t ReminderTexts) nameWithDose(item domain.ReminderMessageItem) string {
	if item.Dose == "" {
		return item.MedName
	}

	return item.MedName + doseSeparator + item.Dose
}

func ceilMinutes(d time.Duration) int {
	if d <= 0 {
		return 0
	}

	return int((d + time.Minute - 1) / time.Minute)
}
