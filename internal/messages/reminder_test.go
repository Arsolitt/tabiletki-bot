package messages

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestReminderHeader(t *testing.T) {
	texts := ReminderRU()
	scheduled := reminderTestScheduled()
	clock := reminderTestClock()

	tests := []struct {
		name        string
		kind        domain.ReminderKind
		scheduledAt time.Time
		now         time.Time
		want        string
	}{
		{
			name:        "early ahead",
			kind:        domain.ReminderEarly,
			scheduledAt: scheduled,
			now:         scheduled.Add(-15 * time.Minute),
			want:        "💊 Через 15 минут, в 09:00",
		},
		{
			name:        "early a day ahead",
			kind:        domain.ReminderEarly,
			scheduledAt: scheduled.Add(24 * time.Hour),
			now:         scheduled,
			want:        "💊 Через сутки, в 09:00",
		},
		{
			name:        "final with lead",
			kind:        domain.ReminderFinal,
			scheduledAt: scheduled,
			now:         scheduled.Add(-15 * time.Minute),
			want:        "💊 Приём в 09:00 (через 15 минут)",
		},
		{
			name:        "final at intake time",
			kind:        domain.ReminderFinal,
			scheduledAt: scheduled,
			now:         scheduled,
			want:        "💊 Приём в 09:00",
		},
		{
			name:        "final with zero lead",
			kind:        domain.ReminderFinal,
			scheduledAt: scheduled,
			now:         scheduled.Add(-30 * time.Second),
			want:        "💊 Приём в 09:00",
		},
		{
			name:        "final just late",
			kind:        domain.ReminderFinal,
			scheduledAt: scheduled,
			now:         scheduled.Add(30 * time.Second),
			want:        "💊 Приём в 09:00",
		},
		{
			name:        "final overdue",
			kind:        domain.ReminderFinal,
			scheduledAt: scheduled,
			now:         scheduled.Add(80 * time.Minute),
			want:        "⏳ Просрочено на 1 ч 20 мин, приём был в 09:00",
		},
		{
			name:        "early overdue",
			kind:        domain.ReminderEarly,
			scheduledAt: scheduled,
			now:         scheduled.Add(80 * time.Minute),
			want:        "⏳ Просрочено на 1 ч 20 мин, приём был в 09:00",
		},
		{
			name:        "repeat",
			kind:        domain.ReminderRepeat,
			scheduledAt: scheduled,
			now:         scheduled,
			want:        "⏰ Пора принимать (09:00)",
		},
		{
			name:        "snooze",
			kind:        domain.ReminderSnooze,
			scheduledAt: scheduled,
			now:         scheduled.Add(10 * time.Minute),
			want:        "⏰ Пора принимать (09:00)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := texts.Header(tt.kind, clock, tt.scheduledAt, tt.now); got != tt.want {
				t.Errorf("Header(%s) = %q, want %q", tt.kind, got, tt.want)
			}
		})
	}
}

func TestReminderRender(t *testing.T) {
	texts := ReminderRU()
	loc := reminderTestLocation()
	resolved := reminderTestScheduled().Add(2 * time.Minute)
	missedAt := reminderTestScheduled().Add(5 * time.Minute)

	t.Run("layout", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{
				IntakeID:     11,
				Position:     1,
				MedName:      "Аторвастатин",
				Dose:         "1 таблетка",
				IntakeStatus: domain.IntakeNotified,
			},
			{
				IntakeID:     12,
				Position:     2,
				MedName:      "Метформин",
				Dose:         "2 таблетки",
				Note:         "после еды",
				IntakeStatus: domain.IntakeNotified,
			},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n" +
			"• Аторвастатин — 1 таблетка\n" +
			"• Метформин — 2 таблетки\n" +
			"  после еды"

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})

	t.Run("partial confirmation", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{
				IntakeID:     11,
				Position:     1,
				MedName:      "Аторвастатин",
				Dose:         "1 таблетка",
				IntakeStatus: domain.IntakeTaken,
				ResolvedAt:   &resolved,
			},
			{IntakeID: 12, Position: 2, MedName: "Метформин", Dose: "2 таблетки", IntakeStatus: domain.IntakeNotified},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n" +
			"✅ Аторвастатин — 1 таблетка (09:02)\n" +
			"• Метформин — 2 таблетки"

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})

	t.Run("late confirmation", func(t *testing.T) {
		late := reminderTestScheduled().Add(90 * time.Minute)
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{
				IntakeID:     11,
				Position:     1,
				MedName:      "Аторвастатин",
				Dose:         "1 таблетка",
				IntakeStatus: domain.IntakeTaken,
				ResolvedAt:   &late,
				MissedAt:     &missedAt,
			},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n✅ Аторвастатин — 1 таблетка (10:30) (с опозданием)"

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})

	t.Run("skipped and missed", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{
				IntakeID:     11,
				Position:     1,
				MedName:      "Аторвастатин",
				Dose:         "1 таблетка",
				IntakeStatus: domain.IntakeSkipped,
			},
			{IntakeID: 12, Position: 2, MedName: "Метформин", Dose: "2 таблетки", IntakeStatus: domain.IntakeMissed},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n" +
			"⏭\uFE0F Аторвастатин — 1 таблетка\n" +
			"❌ Метформин — 2 таблетки"

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})

	t.Run("last in course", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{
				IntakeID:     11,
				Position:     1,
				MedName:      "Аторвастатин",
				Dose:         "1 таблетка",
				IntakeStatus: domain.IntakeNotified,
			},
			{
				IntakeID:       12,
				Position:       2,
				MedName:        "Метформин",
				IntakeStatus:   domain.IntakeNotified,
				IsLastInCourse: true,
			},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n" +
			"• Аторвастатин — 1 таблетка\n" +
			"• Метформин\n" +
			"Это последний приём курса."

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})

	t.Run("empty", func(t *testing.T) {
		msg := domain.ReminderMessage{Kind: domain.ReminderFinal}

		if got := texts.Render(msg, loc); got != "Напоминание больше не актуально." {
			t.Errorf("Render() = %q, want the empty text", got)
		}
	})

	t.Run("verbatim name", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{IntakeID: 11, Position: 1, MedName: "<b>Med_1</b>", IntakeStatus: domain.IntakeNotified},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n• <b>Med_1</b>"

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})

	t.Run("position order", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{IntakeID: 12, Position: 2, MedName: "Второй", IntakeStatus: domain.IntakeNotified},
			{IntakeID: 11, Position: 1, MedName: "Первый", IntakeStatus: domain.IntakeNotified},
		})

		want := "💊 Приём в 09:00 (через 15 минут)\n• Первый\n• Второй"

		if got := texts.Render(msg, loc); got != want {
			t.Errorf("Render() = %q, want %q", got, want)
		}
	})
}

func TestReminderButtons(t *testing.T) {
	texts := ReminderRU()

	t.Run("early with two open", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderEarly, []domain.ReminderMessageItem{
			{IntakeID: 11, Position: 1, MedName: "Аторвастатин", IntakeStatus: domain.IntakeNotified},
			{IntakeID: 12, Position: 2, MedName: "Метформин", IntakeStatus: domain.IntakePending},
		})

		want := [][]domain.Button{
			{{Text: "✅ Аторвастатин", CallbackData: CBReminderOK(500, 11)}},
			{{Text: "✅ Метформин", CallbackData: CBReminderOK(500, 12)}},
			{{Text: "⏭\uFE0F Пропустить", CallbackData: CBReminderSkip(500)}},
		}

		rows := texts.Buttons(msg)
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("Buttons() = %+v, want %+v", rows, want)
		}
	})

	t.Run("final with one open", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{IntakeID: 11, Position: 1, MedName: "Аторвастатин", IntakeStatus: domain.IntakeNotified},
		})

		want := [][]domain.Button{
			{{Text: "✅ Аторвастатин", CallbackData: CBReminderOK(500, 11)}},
			{
				{Text: "💤 Отложить", CallbackData: CBReminderSnooze(500)},
				{Text: "⏭\uFE0F Пропустить", CallbackData: CBReminderSkip(500)},
			},
		}

		rows := texts.Buttons(msg)
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("Buttons() = %+v, want %+v", rows, want)
		}
	})

	t.Run("final with six open", func(t *testing.T) {
		items := make([]domain.ReminderMessageItem, 0, 6)
		for index := range 6 {
			items = append(items, domain.ReminderMessageItem{
				IntakeID:     int64(index + 1),
				Position:     index + 1,
				MedName:      "Лекарство",
				IntakeStatus: domain.IntakeNotified,
			})
		}

		rows := texts.Buttons(reminderTestMessage(domain.ReminderFinal, items))
		if len(rows) != 8 {
			t.Fatalf("Buttons() rows = %d, want 8", len(rows))
		}

		takeAll := rows[6]
		if len(takeAll) != 1 || takeAll[0].Text != "✅ Принять все" ||
			takeAll[0].CallbackData != CBReminderAll(500) {
			t.Errorf("take all row = %+v, want a single take-all button", takeAll)
		}

		service := rows[7]
		if len(service) != 2 || service[0].Text != "💤 Отложить" ||
			service[1].Text != "⏭\uFE0F Пропустить" {
			t.Errorf("service row = %+v, want snooze and skip", service)
		}
	})

	t.Run("all taken", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{IntakeID: 11, Position: 1, MedName: "Аторвастатин", IntakeStatus: domain.IntakeTaken},
			{IntakeID: 12, Position: 2, MedName: "Метформин", IntakeStatus: domain.IntakeTaken},
		})

		if rows := texts.Buttons(msg); rows != nil {
			t.Errorf("Buttons() = %+v, want nil", rows)
		}
	})

	t.Run("only missed", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{IntakeID: 11, Position: 1, MedName: "Аторвастатин", IntakeStatus: domain.IntakeMissed},
			{IntakeID: 12, Position: 2, MedName: "Метформин", IntakeStatus: domain.IntakeMissed},
		})

		want := [][]domain.Button{
			{{Text: "✅ Аторвастатин", CallbackData: CBReminderOK(500, 11)}},
			{{Text: "✅ Метформин", CallbackData: CBReminderOK(500, 12)}},
		}

		rows := texts.Buttons(msg)
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("Buttons() = %+v, want %+v", rows, want)
		}
	})

	t.Run("no items", func(t *testing.T) {
		msg := domain.ReminderMessage{ID: 500, Kind: domain.ReminderFinal}

		if rows := texts.Buttons(msg); rows != nil {
			t.Errorf("Buttons() = %+v, want nil", rows)
		}
	})
}

func TestReminderConfirmRowsFitTelegramLimit(t *testing.T) {
	texts := ReminderRU()

	cases := []struct {
		name string
		med  string
	}{
		{name: "cyrillic name at limit", med: strings.Repeat("я", domain.MaxMedNameRunes)},
		{
			name: "astral emoji name at limit",
			med: strings.Repeat("😀", domain.MaxMedNameRunes/2) +
				strings.Repeat("я", domain.MaxMedNameRunes/2),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
				{IntakeID: 11, Position: 1, MedName: tc.med, IntakeStatus: domain.IntakeNotified},
			})

			rows := texts.ConfirmRows(msg)
			if len(rows) != 1 || len(rows[0]) != 1 {
				t.Fatalf("confirm rows = %+v, want one button", rows)
			}

			button := rows[0][0]
			if units := len(utf16.Encode([]rune(button.Text))); units > 64 {
				t.Fatalf("button text %q is %d UTF-16 units, want at most 64", button.Text, units)
			}

			full := "✅ " + tc.med
			clipped := strings.TrimSuffix(button.Text, "…")
			if clipped == button.Text {
				t.Fatalf("button text %q is not truncated", button.Text)
			}

			if !strings.HasPrefix(full, clipped) {
				t.Fatalf("button text %q does not keep a whole-rune prefix of %q", clipped, full)
			}

			if button.CallbackData != CBReminderOK(500, 11) {
				t.Errorf("callback data = %q, want the intake callback", button.CallbackData)
			}
		})
	}

	t.Run("short name unchanged", func(t *testing.T) {
		msg := reminderTestMessage(domain.ReminderFinal, []domain.ReminderMessageItem{
			{IntakeID: 11, Position: 1, MedName: "Аторвастатин", IntakeStatus: domain.IntakeNotified},
		})

		rows := texts.ConfirmRows(msg)
		if got := rows[0][0].Text; got != "✅ Аторвастатин" {
			t.Errorf("button text = %q, want the untouched label", got)
		}
	})
}

func TestReminderSnoozeButtons(t *testing.T) {
	texts := ReminderRU()

	want := [][]domain.Button{
		{
			{Text: "💤 10 мин", CallbackData: CBReminderSnoozeFor(500, 10)},
			{Text: "💤 30 мин", CallbackData: CBReminderSnoozeFor(500, 30)},
			{Text: "💤 1 ч", CallbackData: CBReminderSnoozeFor(500, 60)},
		},
		{{Text: "⬅\uFE0F Назад", CallbackData: CBReminderBack(500)}},
	}

	if rows := texts.SnoozeButtons(500); !reflect.DeepEqual(rows, want) {
		t.Errorf("SnoozeButtons() = %+v, want %+v", rows, want)
	}
}

func reminderTestScheduled() time.Time {
	return time.Date(2026, time.December, 12, 6, 0, 0, 0, time.UTC)
}

func reminderTestClock() domain.LocalTime {
	return domain.LocalTime{Hour: 9}
}

func reminderTestLocation() *time.Location {
	const moscowOffsetSeconds = 3 * 60 * 60

	return time.FixedZone("MSK", moscowOffsetSeconds)
}

func reminderTestMessage(kind domain.ReminderKind, items []domain.ReminderMessageItem) domain.ReminderMessage {
	scheduled := reminderTestScheduled()

	return domain.ReminderMessage{
		DeliveredAt: scheduled.Add(-15 * time.Minute),
		ScheduledAt: scheduled,
		Kind:        kind,
		Items:       items,
		IntakeClock: reminderTestClock(),
		ID:          500,
		ChatID:      1001,
	}
}
