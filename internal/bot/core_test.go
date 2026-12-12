package bot

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
)

const (
	futureOffset       = 24 * time.Hour
	pastOffset         = 2 * time.Hour
	reminderTelegramID = 555
	settingsMessageID  = 4242
	resetMessageID     = 77
)

func TestSettingsScreen(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))

	screen := lastSent(t, tb)
	if !strings.Contains(screen.Text, fmt.Sprintf(messages.CoreRU().SettingsZoneFmt, "Москва")) {
		t.Fatalf("settings text = %q, want the Moscow zone", screen.Text)
	}

	if !regexp.MustCompile(`Сейчас у вас \d{2}:\d{2}`).MatchString(screen.Text) {
		t.Fatalf("settings text = %q, want the local clock", screen.Text)
	}

	if !strings.Contains(screen.Text, fmt.Sprintf(messages.CoreRU().SettingsLeadFmt, "15 минут")) {
		t.Fatalf("settings text = %q, want the lead", screen.Text)
	}

	for _, data := range []string{
		messages.CBSettingsZone(),
		messages.CBSettingsLead(),
		resetOpenCallback(),
	} {
		if !hasButton(screen.Inline, data) {
			t.Fatalf("settings keyboard %+v has no %q button", screen.Inline, data)
		}
	}
}

func TestSettingsZoneChange(t *testing.T) {
	tb := newTestBot(t)
	past, future := seedSchedule(t, tb, tb.ChatID)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsZone()))

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogSettingsTZ {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogSettingsTZ)
	}

	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsZonePick("Asia/Yekaterinburg")))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsZoneConfirm("Asia/Yekaterinburg")))

	if zone := userOf(t, tb, tb.ChatID).Timezone; zone != "Asia/Yekaterinburg" {
		t.Fatalf("timezone = %q, want Asia/Yekaterinburg", zone)
	}

	requireGone(t, tb, future.ID)
	requireIntake(t, tb, past.ID)
	requireSavedSettings(t, tb, "Екатеринбург")
	requireRedrawnReminder(t, tb, messages.ReminderRU().Empty)

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}

	if triggers := tb.Triggers(); triggers != 1 {
		t.Fatalf("triggers = %d, want 1", triggers)
	}
}

func TestSettingsLeadChange(t *testing.T) {
	tb := newTestBot(t)
	_, future := seedSchedule(t, tb, tb.ChatID)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsLead()))

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogSettingsLead {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogSettingsLead)
	}

	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsLeadPick(60)))

	if lead := userOf(t, tb, tb.ChatID).DefaultLeadMinutes; lead != 60 {
		t.Fatalf("lead = %d, want 60", lead)
	}

	requireGone(t, tb, future.ID)
	requireRedrawnReminder(t, tb, messages.ReminderRU().Empty)

	if triggers := tb.Triggers(); triggers != 1 {
		t.Fatalf("triggers = %d, want 1", triggers)
	}
}

func TestSettingsLeadByText(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsLead()))
	tb.Do(tb.Say(tb.ChatID, "1ч"))

	if lead := userOf(t, tb, tb.ChatID).DefaultLeadMinutes; lead != 60 {
		t.Fatalf("lead = %d, want 60", lead)
	}

	screen := lastSent(t, tb)
	if !strings.HasPrefix(screen.Text, messages.CoreRU().Saved) {
		t.Fatalf("settings answer = %q, want the saved screen", screen.Text)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestSettingsBackFromZones(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsZone()))

	zoneScreen := lastEdit(t, tb)
	if len(zoneScreen.Inline) != 10 {
		t.Fatalf("settings zone keyboard rows = %d, want 10", len(zoneScreen.Inline))
	}

	backRow := zoneScreen.Inline[len(zoneScreen.Inline)-1]
	if len(backRow) != 1 || backRow[0].CallbackData != messages.CBSettingsHome() {
		t.Fatalf("settings zone keyboard last row = %+v, want the back button", backRow)
	}

	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsHome()))

	edit := lastEdit(t, tb)
	if !strings.Contains(edit.Text, messages.CoreRU().SettingsTitle) ||
		strings.HasPrefix(edit.Text, messages.CoreRU().Saved) {
		t.Fatalf("settings screen after back = %q", edit.Text)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestSettingsSearchWithoutResults(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsZone()))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBSettingsZoneSearch()))
	tb.Do(tb.Say(tb.ChatID, "ъъъ"))

	if text := lastSent(t, tb).Text; text != messages.CoreRU().ZoneNoResults {
		t.Fatalf("answer = %q, want the no-results text", text)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogSettingsTZSearch {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogSettingsTZSearch)
	}
}

func TestHistoryWithOutcomes(t *testing.T) {
	tb := newTestBot(t)
	loc := moscow(t)
	now := tb.now()
	today := domain.LocalDateIn(now, loc)

	med := tb.SeedMed(domain.Medication{
		Name:       "Аторвастатин",
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: 9}}},
	})

	late := now.Add(-time.Hour)
	seedIntake(t, tb, med.ID, tb.ChatID, today, domain.LocalTime{Hour: 9}, domain.IntakeTaken, now, nil)
	seedIntake(t, tb, med.ID, tb.ChatID, today.AddDays(-1), domain.LocalTime{Hour: 9},
		domain.IntakeSkipped, now, nil)
	seedIntake(t, tb, med.ID, tb.ChatID, today.AddDays(-1), domain.LocalTime{Hour: 21},
		domain.IntakeTaken, now, &late)
	seedIntake(t, tb, med.ID, tb.ChatID, today.AddDays(-2), domain.LocalTime{Hour: 9},
		domain.IntakeMissed, now, nil)

	tb.Do(tb.Cmd(tb.ChatID, "/history"))

	text := lastSent(t, tb).Text
	want := []string{
		"09:00 — Аторвастатин: принято",
		"09:00 — Аторвастатин: пропущено",
		"21:00 — Аторвастатин: принято позже",
		"09:00 — Аторвастатин: пропущено",
		"Аторвастатин: 50% (2 из 4)",
	}

	position := 0
	for _, line := range want {
		found := strings.Index(text[position:], line)
		if found < 0 {
			t.Fatalf("history %q misses %q at or after %d", text, line, position)
		}

		position += found + len(line)
	}
}

func TestHistoryEmpty(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/history"))

	answer := lastSent(t, tb)
	if answer.Text != messages.CoreRU().HistoryEmpty || len(answer.Reply) == 0 {
		t.Fatalf("history answer = %+v", answer)
	}
}

func TestResetDeletesEverything(t *testing.T) {
	tb := newTestBot(t)
	tb.SeedMed(domain.Medication{
		Name:       "Метформин",
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: 9}}},
	})

	tb.Do(tb.Cmd(tb.ChatID, "/reset"))

	prompt := lastSent(t, tb)
	if prompt.Text != messages.CoreRU().ResetPrompt || !hasButton(prompt.Inline, messages.CBResetYes()) ||
		!hasButton(prompt.Inline, messages.CBResetNo()) {
		t.Fatalf("reset prompt = %+v", prompt)
	}

	tb.Do(tb.Press(tb.ChatID, resetMessageID, messages.CBResetYes()))

	if text := lastEdit(t, tb).Text; text != messages.CoreRU().ResetDone {
		t.Fatalf("reset answer = %q", text)
	}

	if _, err := tb.Store.GetUser(context.Background(), tb.ChatID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("user after reset: %v, want not found", err)
	}

	count, err := tb.Store.CountMedications(context.Background(), tb.ChatID)
	if err != nil {
		t.Fatalf("count medications: %v", err)
	}

	if count != 0 {
		t.Fatalf("medications after reset = %d, want 0", count)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestResetKeepsEverything(t *testing.T) {
	tb := newTestBot(t)
	med := tb.SeedMed(domain.Medication{
		Name:       "Метформин",
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: 9}}},
	})

	tb.Do(tb.Cmd(tb.ChatID, "/reset"))
	tb.Do(tb.Press(tb.ChatID, resetMessageID, messages.CBResetNo()))

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}

	if kept := tb.Med(med.ID); kept.ID != med.ID {
		t.Fatalf("medication after reset = %+v", kept)
	}

	if text := lastSent(t, tb).Text; text != messages.CoreRU().CancelDone {
		t.Fatalf("answer = %q", text)
	}
}

func TestSettingsResetButton(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/settings"))
	tb.Do(tb.Press(tb.ChatID, settingsMessageID, resetOpenCallback()))

	if text := lastEdit(t, tb).Text; text != messages.CoreRU().ResetPrompt {
		t.Fatalf("reset prompt = %q", text)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogResetConfirm {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogResetConfirm)
	}

	tb.Do(tb.Press(tb.ChatID, settingsMessageID, messages.CBResetNo()))

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestRedrawReminders(t *testing.T) {
	tb := newTestBot(t)
	loc := moscow(t)
	now := tb.now()
	today := domain.LocalDateIn(now, loc)

	med := tb.SeedMed(domain.Medication{
		Name:       "Метформин",
		DayPattern: domain.DayPatternEveryDay,
		Times: []domain.MedicationTime{
			{Clock: domain.LocalTime{Hour: 9}},
			{Clock: domain.LocalTime{Hour: 10}},
		},
	})

	first := seedIntake(t, tb, med.ID, tb.ChatID, today, domain.LocalTime{Hour: 9}, domain.IntakePending, now, nil)
	second := seedIntake(t, tb, med.ID, tb.ChatID, today, domain.LocalTime{Hour: 10}, domain.IntakePending, now, nil)
	messageID := seedReminderMessage(t, tb, first, second)

	if _, err := tb.Store.CloseIntake(context.Background(), tb.ChatID, first.ID, domain.IntakeTaken, now); err != nil {
		t.Fatalf("close first intake: %v", err)
	}

	if err := tb.redrawReminders(context.Background(), []int64{messageID, 999}); err != nil {
		t.Fatalf("redraw reminders: %v", err)
	}

	edits := tb.Edits()
	if len(edits) != 1 {
		t.Fatalf("edits = %d, want 1 (the unknown message is skipped)", len(edits))
	}

	if edits[0].MessageID != reminderTelegramID || !strings.Contains(edits[0].Text, "✅ Метформин") {
		t.Fatalf("first redraw = %+v", edits[0])
	}

	if !hasButton(edits[0].Inline, messages.CBReminderOK(messageID, second.ID)) {
		t.Fatalf("open item lost its confirm row: %+v", edits[0].Inline)
	}

	if _, err := tb.Store.CloseIntake(
		context.Background(),
		tb.ChatID,
		second.ID,
		domain.IntakeSkipped,
		now,
	); err != nil {
		t.Fatalf("close second intake: %v", err)
	}

	if err := tb.redrawReminders(context.Background(), []int64{messageID}); err != nil {
		t.Fatalf("redraw reminders: %v", err)
	}

	last := lastEdit(t, tb)
	if len(last.Inline) != 0 {
		t.Fatalf("keyboard after closing every item = %+v, want none", last.Inline)
	}

	if !strings.Contains(last.Text, "⏭ Метформин") {
		t.Fatalf("redrawn text = %q", last.Text)
	}
}

func seedSchedule(t *testing.T, tb *testBot, chatID int64) (domain.Intake, domain.Intake) {
	t.Helper()

	loc := moscow(t)
	now := tb.now()
	today := domain.LocalDateIn(now, loc)

	med := tb.SeedMed(domain.Medication{
		Name:       "Метформин",
		ChatID:     chatID,
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: 9}}},
	})

	past := seedIntake(t, tb, med.ID, chatID, today, domain.LocalTime{Hour: 8},
		domain.IntakePending, now.Add(-pastOffset), nil)
	futureDate := domain.LocalDateIn(now.Add(futureOffset), loc)
	future := seedIntake(t, tb, med.ID, chatID, futureDate, domain.LocalTime{Hour: 9},
		domain.IntakePending, now.Add(futureOffset), nil)

	seedReminderMessage(t, tb, future)

	return past, future
}

func seedIntake(
	t *testing.T,
	tb *testBot,
	medID, chatID int64,
	date domain.LocalDate,
	clock domain.LocalTime,
	status domain.IntakeStatus,
	scheduledAt time.Time,
	missedAt *time.Time,
) domain.Intake {
	t.Helper()

	intake, err := tb.Store.EnsureIntake(context.Background(), domain.Intake{
		ChatID:       chatID,
		MedicationID: medID,
		LocalDate:    date,
		Clock:        clock,
		Dose:         "1 таблетка",
		ScheduledAt:  scheduledAt,
		Status:       status,
		MissedAt:     missedAt,
	})
	if err != nil {
		t.Fatalf("seed intake: %v", err)
	}

	return intake
}

func seedReminderMessage(t *testing.T, tb *testBot, intakes ...domain.Intake) int64 {
	t.Helper()

	ctx := context.Background()
	now := tb.now()
	first := intakes[0]

	items := make([]domain.ReminderMessageItem, 0, len(intakes))
	for position, intake := range intakes {
		items = append(items, domain.ReminderMessageItem{
			IntakeID: intake.ID,
			Position: position,
			MedName:  "Метформин",
			Dose:     intake.Dose,
		})
	}

	id, err := tb.Store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      first.ChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: first.Clock,
		ScheduledAt: first.ScheduledAt,
		LeadMinutes: fixtureLead,
		Items:       items,
	})
	if err != nil {
		t.Fatalf("create reminder message: %v", err)
	}

	err = tb.Store.CommitReminderSent(ctx, storage.CommitSent{
		MessageID:  id,
		TelegramID: reminderTelegramID,
		SentAt:     now,
		Kind:       domain.ReminderEarly,
	})
	if err != nil {
		t.Fatalf("deliver reminder message: %v", err)
	}

	return id
}

func requireGone(t *testing.T, tb *testBot, intakeID int64) {
	t.Helper()

	if _, err := tb.Store.GetIntake(context.Background(), intakeID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("future intake %d: %v, want not found", intakeID, err)
	}
}

func requireIntake(t *testing.T, tb *testBot, intakeID int64) {
	t.Helper()

	if _, err := tb.Store.GetIntake(context.Background(), intakeID); err != nil {
		t.Fatalf("past intake %d: %v, want kept", intakeID, err)
	}
}

func requireSavedSettings(t *testing.T, tb *testBot, city string) {
	t.Helper()

	for _, edit := range tb.Edits() {
		if edit.MessageID == settingsMessageID && strings.HasPrefix(edit.Text, messages.CoreRU().Saved) &&
			strings.Contains(edit.Text, city) {
			return
		}
	}

	t.Fatalf("edits %+v carry no saved settings screen with %q", tb.Edits(), city)
}

func requireRedrawnReminder(t *testing.T, tb *testBot, want string) {
	t.Helper()

	for _, edit := range tb.Edits() {
		if edit.MessageID == reminderTelegramID && edit.Text == want {
			return
		}
	}

	t.Fatalf("edits %+v do not redraw the reminder to %q", tb.Edits(), want)
}

func moscow(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation(fixtureZone)
	if err != nil {
		t.Fatalf("load %s: %v", fixtureZone, err)
	}

	return loc
}
