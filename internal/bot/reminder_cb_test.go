package bot

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
)

const (
	rcFirstHour        = 9
	rcSecondHour       = 10
	rcTelegramID       = 5001
	rcSecondTelegramID = 5002
	rcOtherChatID      = 2002
	rcUnknownMessageID = 999999
	rcBadSnooze        = 99
	rcTen              = 10
	rcThirty           = 30
	rcHour             = 60
	rcTolerance        = time.Second
	rcCutoff           = 25 * time.Minute
)

type rcSeed struct {
	Intakes    []domain.Intake
	MessageID  int64
	TelegramID int
}

func rcBot(t *testing.T) *testBot {
	t.Helper()

	tb := newTestBot(t)
	tb.Mount(tb.ReminderRoutes())

	return tb
}

func rcMedication(t *testing.T, tb *testBot, name string, hour int) domain.Medication {
	t.Helper()

	return tb.SeedMed(domain.Medication{
		Name:       name,
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: hour}}},
	})
}

func rcIntake(
	t *testing.T,
	tb *testBot,
	med domain.Medication,
	hour int,
	status domain.IntakeStatus,
	missedAt *time.Time,
) domain.Intake {
	t.Helper()

	return rcIntakeAt(t, tb, med, hour, tb.now(), status, missedAt)
}

func rcIntakeAt(
	t *testing.T,
	tb *testBot,
	med domain.Medication,
	hour int,
	scheduledAt time.Time,
	status domain.IntakeStatus,
	missedAt *time.Time,
) domain.Intake {
	t.Helper()

	intake, err := tb.Store.EnsureIntake(context.Background(), domain.Intake{
		ChatID:       med.ChatID,
		MedicationID: med.ID,
		LocalDate:    domain.LocalDateIn(tb.now(), moscow(t)),
		Clock:        domain.LocalTime{Hour: hour},
		ScheduledAt:  scheduledAt,
		Status:       status,
		MissedAt:     missedAt,
	})
	if err != nil {
		t.Fatalf("seed intake of %s: %v", med.Name, err)
	}

	return intake
}

func rcMessage(t *testing.T, tb *testBot, telegramID int, intakes ...domain.Intake) rcSeed {
	t.Helper()

	return rcMessageWithKind(t, tb, domain.ReminderFinal, telegramID, intakes...)
}

func rcMessageWithKind(
	t *testing.T,
	tb *testBot,
	kind domain.ReminderKind,
	telegramID int,
	intakes ...domain.Intake,
) rcSeed {
	t.Helper()

	ctx := context.Background()
	now := tb.now()
	items := make([]domain.ReminderMessageItem, 0, len(intakes))

	for position, intake := range intakes {
		med, err := tb.Store.GetMedication(ctx, intake.ChatID, intake.MedicationID)
		if err != nil {
			t.Fatalf("load medication %d: %v", intake.MedicationID, err)
		}

		items = append(items, domain.ReminderMessageItem{
			IntakeID: intake.ID,
			Position: position,
			MedName:  med.Name,
			Dose:     intake.Dose,
		})
	}

	first := intakes[0]

	id, err := tb.Store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      first.ChatID,
		Kind:        kind,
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
		TelegramID: telegramID,
		SentAt:     now,
		Kind:       kind,
		IntakeIDs:  rcIntakeIDsOf(intakes),
		Cutoff:     now.Add(domain.RepeatInterval),
	})
	if err != nil {
		t.Fatalf("deliver reminder message: %v", err)
	}

	return rcSeed{Intakes: intakes, MessageID: id, TelegramID: telegramID}
}

func rcRepeat(t *testing.T, tb *testBot, intake domain.Intake) {
	t.Helper()

	now := tb.now()

	_, _, err := tb.Store.EnsureReminder(context.Background(), domain.Reminder{
		ChatID:      intake.ChatID,
		IntakeID:    intake.ID,
		Kind:        domain.ReminderRepeat,
		FireAt:      now.Add(-time.Minute),
		Status:      domain.ReminderScheduled,
		RepeatIndex: 1,
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("seed repeat of intake %d: %v", intake.ID, err)
	}
}

func rcRepeatStatus(t *testing.T, tb *testBot, intake domain.Intake) domain.ReminderStatus {
	t.Helper()

	stored, created, err := tb.Store.EnsureReminder(context.Background(), domain.Reminder{
		ChatID:      intake.ChatID,
		IntakeID:    intake.ID,
		Kind:        domain.ReminderRepeat,
		FireAt:      tb.now(),
		Status:      domain.ReminderScheduled,
		RepeatIndex: 1,
		CreatedAt:   tb.now(),
	})
	if err != nil {
		t.Fatalf("read repeat of intake %d: %v", intake.ID, err)
	}

	if created {
		t.Fatalf("the seeded repeat of intake %d is gone", intake.ID)
	}

	return stored.Status
}

func rcDue(t *testing.T, tb *testBot, at time.Time) []domain.DueReminder {
	t.Helper()

	due, err := tb.Store.ListDueReminders(context.Background(), at)
	if err != nil {
		t.Fatalf("list due reminders: %v", err)
	}

	return due
}

func rcScheduled(due []domain.DueReminder, intakeID int64) bool {
	for _, item := range due {
		if item.IntakeID == intakeID {
			return true
		}
	}

	return false
}

func rcIntakeAfter(t *testing.T, tb *testBot, intakeID int64) domain.Intake {
	t.Helper()

	intake, err := tb.Store.GetIntake(context.Background(), intakeID)
	if err != nil {
		t.Fatalf("load intake %d: %v", intakeID, err)
	}

	return intake
}

func rcMessageAt(t *testing.T, tb *testBot, messageID int64) domain.ReminderMessage {
	t.Helper()

	msg, err := tb.Store.GetReminderMessage(context.Background(), messageID)
	if err != nil {
		t.Fatalf("load reminder message %d: %v", messageID, err)
	}

	return msg
}

func rcSingleEdit(t *testing.T, tb *testBot, telegramID int) Edit {
	t.Helper()

	edits := tb.Edits()
	if len(edits) != 1 || edits[0].MessageID != telegramID {
		t.Fatalf("edits = %+v, want one edit of message %d", edits, telegramID)
	}

	return edits[0]
}

func rcRows(texts messages.ReminderTexts, msgID int64, items ...domain.ReminderMessageItem) [][]domain.Button {
	rows := make([][]domain.Button, 0, len(items))
	for _, item := range items {
		rows = append(rows, []domain.Button{{
			Text:         fmt.Sprintf(texts.Confirm, item.MedName),
			CallbackData: messages.CBReminderOK(msgID, item.IntakeID),
		}})
	}

	return rows
}

func rcSnoozeRows(texts messages.ReminderTexts, msgID int64) [][]domain.Button {
	return [][]domain.Button{
		{
			{Text: texts.SnoozeTen, CallbackData: messages.CBReminderSnoozeFor(msgID, rcTen)},
			{Text: texts.SnoozeThirty, CallbackData: messages.CBReminderSnoozeFor(msgID, rcThirty)},
			{Text: texts.SnoozeHour, CallbackData: messages.CBReminderSnoozeFor(msgID, rcHour)},
		},
		{{Text: texts.Back, CallbackData: messages.CBReminderBack(msgID)}},
	}
}

func rcFullRows(texts messages.ReminderTexts, msgID int64, items ...domain.ReminderMessageItem) [][]domain.Button {
	rows := rcRows(texts, msgID, items...)
	rows = append(rows,
		[]domain.Button{{Text: texts.TakeAll, CallbackData: messages.CBReminderAll(msgID)}},
		[]domain.Button{
			{Text: texts.Snooze, CallbackData: messages.CBReminderSnooze(msgID)},
			{Text: texts.Skip, CallbackData: messages.CBReminderSkip(msgID)},
		},
	)

	return rows
}

func rcIntakeIDsOf(intakes []domain.Intake) []int64 {
	ids := make([]int64, 0, len(intakes))
	for _, intake := range intakes {
		ids = append(ids, intake.ID)
	}

	return ids
}

func TestReminderConfirmOne(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	loc := moscow(t)
	now := tb.now()

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)
	rcRepeat(t, tb, firstIntake)
	rcRepeat(t, tb, secondIntake)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, firstIntake.ID)))

	requireToasts(t, tb, texts.ToastTaken)
	edit := rcSingleEdit(t, tb, seed.TelegramID)

	closed := rcIntakeAfter(t, tb, firstIntake.ID)
	if closed.Status != domain.IntakeTaken || closed.ResolvedAt == nil {
		t.Fatalf("confirmed intake = %+v, want taken with a resolution time", closed)
	}

	wantTaken := fmt.Sprintf(texts.ItemTaken, first.Name, closed.ResolvedAt.In(loc).Format(clockLayout))
	if !strings.Contains(edit.Text, wantTaken) {
		t.Fatalf("redrawn text %q has no %q", edit.Text, wantTaken)
	}

	if !strings.Contains(edit.Text, fmt.Sprintf(texts.ItemOpen, second.Name)) {
		t.Fatalf("redrawn text %q has no open line for %q", edit.Text, second.Name)
	}

	wantRows := [][]domain.Button{
		{
			{
				Text:         fmt.Sprintf(texts.Confirm, second.Name),
				CallbackData: messages.CBReminderOK(seed.MessageID, secondIntake.ID),
			},
		},
		{
			{Text: texts.Snooze, CallbackData: messages.CBReminderSnooze(seed.MessageID)},
			{Text: texts.Skip, CallbackData: messages.CBReminderSkip(seed.MessageID)},
		},
	}
	if !reflect.DeepEqual(edit.Inline, wantRows) {
		t.Fatalf("keyboard = %+v, want %+v", edit.Inline, wantRows)
	}

	if status := rcRepeatStatus(t, tb, firstIntake); status != domain.ReminderCancelled {
		t.Fatalf("repeat of the confirmed intake = %q, want cancelled", status)
	}

	if status := rcRepeatStatus(t, tb, secondIntake); status != domain.ReminderScheduled {
		t.Fatalf("repeat of the open intake = %q, want scheduled", status)
	}

	if due := rcDue(t, tb, now); !rcScheduled(due, secondIntake.ID) {
		t.Fatalf("open intake %d lost its repeat", secondIntake.ID)
	}

	if open := rcIntakeAfter(t, tb, secondIntake.ID); open.Status != domain.IntakeNotified {
		t.Fatalf("second intake = %+v, want notified", open)
	}
}

func TestReminderConfirmSecond(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, firstIntake.ID)))
	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, secondIntake.ID)))

	requireToasts(t, tb, texts.ToastTaken, texts.ToastTaken)

	edits := tb.Edits()
	if len(edits) != 2 {
		t.Fatalf("edits = %+v, want two redraws", edits)
	}

	if edits[1].MessageID != seed.TelegramID || len(edits[1].Inline) != 0 {
		t.Fatalf("last redraw = %+v, want the pressed message without a keyboard", edits[1])
	}

	for _, intake := range []domain.Intake{firstIntake, secondIntake} {
		if after := rcIntakeAfter(t, tb, intake.ID); after.Status != domain.IntakeTaken {
			t.Fatalf("intake %d = %+v, want taken", intake.ID, after)
		}
	}
}

func TestReminderTakeAll(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	loc := moscow(t)

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderAll(seed.MessageID)))

	requireToasts(t, tb, texts.ToastAllTaken)
	edit := rcSingleEdit(t, tb, seed.TelegramID)

	if len(edit.Inline) != 0 {
		t.Fatalf("keyboard after taking every item = %+v, want none", edit.Inline)
	}

	for _, intake := range []domain.Intake{firstIntake, secondIntake} {
		closed := rcIntakeAfter(t, tb, intake.ID)
		if closed.Status != domain.IntakeTaken || closed.ResolvedAt == nil {
			t.Fatalf("intake %d = %+v, want taken with a resolution time", intake.ID, closed)
		}

		med := tb.Med(closed.MedicationID)
		want := fmt.Sprintf(texts.ItemTaken, med.Name, closed.ResolvedAt.In(loc).Format(clockLayout))
		if !strings.Contains(edit.Text, want) {
			t.Fatalf("redrawn text %q has no %q", edit.Text, want)
		}
	}
}

func TestReminderSkip(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderSkip(seed.MessageID)))

	requireToasts(t, tb, texts.ToastSkipped)
	edit := rcSingleEdit(t, tb, seed.TelegramID)

	if len(edit.Inline) != 0 {
		t.Fatalf("keyboard after skipping every item = %+v, want none", edit.Inline)
	}

	for _, med := range []domain.Medication{first, second} {
		if !strings.Contains(edit.Text, fmt.Sprintf(texts.ItemSkipped, med.Name)) {
			t.Fatalf("redrawn text %q has no skipped line for %q", edit.Text, med.Name)
		}
	}

	for _, intake := range []domain.Intake{firstIntake, secondIntake} {
		if after := rcIntakeAfter(t, tb, intake.ID); after.Status != domain.IntakeSkipped {
			t.Fatalf("intake %d = %+v, want skipped", intake.ID, after)
		}
	}
}

func TestReminderRepeatedPress(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	taken := rcIntake(t, tb, first, rcFirstHour, domain.IntakeTaken, nil)
	skipped := rcIntake(t, tb, second, rcSecondHour, domain.IntakeSkipped, nil)
	seed := rcMessage(t, tb, rcTelegramID, taken, skipped)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, taken.ID)))
	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, skipped.ID)))

	requireToasts(t, tb, texts.ToastAlready, texts.ToastClosed)

	if edits := tb.Edits(); len(edits) != 0 {
		t.Fatalf("edits = %+v, want none", edits)
	}

	if after := rcIntakeAfter(t, tb, taken.ID); after.Status != domain.IntakeTaken {
		t.Fatalf("taken intake = %+v, want taken", after)
	}

	if after := rcIntakeAfter(t, tb, skipped.ID); after.Status != domain.IntakeSkipped {
		t.Fatalf("skipped intake = %+v, want skipped", after)
	}
}

func TestReminderLateConfirm(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	loc := moscow(t)

	missedAt := tb.now().Add(-time.Hour)
	med := rcMedication(t, tb, "Метформин", rcFirstHour)
	intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakeMissed, &missedAt)
	seed := rcMessage(t, tb, rcTelegramID, intake)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, intake.ID)))

	requireToasts(t, tb, texts.ToastTaken)

	closed := rcIntakeAfter(t, tb, intake.ID)
	if closed.Status != domain.IntakeTaken || !closed.TakenLate() || closed.ResolvedAt == nil {
		t.Fatalf("late intake = %+v, want taken late with a resolution time", closed)
	}

	edit := rcSingleEdit(t, tb, seed.TelegramID)
	want := fmt.Sprintf(texts.ItemTaken, med.Name, closed.ResolvedAt.In(loc).Format(clockLayout)) + texts.TakenLate
	if !strings.Contains(edit.Text, want) {
		t.Fatalf("redrawn text %q has no %q", edit.Text, want)
	}
}

func TestReminderSnoozeMenu(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	loc := moscow(t)

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)
	want := texts.Render(rcMessageAt(t, tb, seed.MessageID), loc)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderSnooze(seed.MessageID)))

	requireToasts(t, tb, "")
	edit := rcSingleEdit(t, tb, seed.TelegramID)

	if edit.Text != want {
		t.Fatalf("snooze menu text = %q, want the unchanged %q", edit.Text, want)
	}

	if wantRows := rcSnoozeRows(texts, seed.MessageID); !reflect.DeepEqual(edit.Inline, wantRows) {
		t.Fatalf("snooze menu keyboard = %+v, want %+v", edit.Inline, wantRows)
	}
}

func TestReminderSnoozeBack(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderSnooze(seed.MessageID)))
	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderBack(seed.MessageID)))

	requireToasts(t, tb, "", "")

	edit := lastEdit(t, tb)
	items := []domain.ReminderMessageItem{
		{IntakeID: firstIntake.ID, Position: 0, MedName: first.Name},
		{IntakeID: secondIntake.ID, Position: 1, MedName: second.Name},
	}
	if wantRows := rcFullRows(texts, seed.MessageID, items...); !reflect.DeepEqual(edit.Inline, wantRows) {
		t.Fatalf("restored keyboard = %+v, want %+v", edit.Inline, wantRows)
	}

	if hasButton(edit.Inline, messages.CBReminderSnoozeFor(seed.MessageID, rcTen)) {
		t.Fatalf("restored keyboard %+v kept the snooze durations", edit.Inline)
	}
}

func TestReminderSnoozeForTenMinutes(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	loc := moscow(t)
	now := tb.now()

	first := rcMedication(t, tb, "Метформин", rcFirstHour)
	second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	firstIntake := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
	secondIntake := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
	seed := rcMessage(t, tb, rcTelegramID, firstIntake, secondIntake)
	rcRepeat(t, tb, firstIntake)
	rcRepeat(t, tb, secondIntake)
	wantText := texts.Render(rcMessageAt(t, tb, seed.MessageID), loc)

	tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderSnoozeFor(seed.MessageID, rcTen)))

	requireToasts(t, tb, fmt.Sprintf(texts.ToastSnoozed, messages.FormatInRU(rcTen)))
	edit := rcSingleEdit(t, tb, seed.TelegramID)

	if edit.Text != wantText {
		t.Fatalf("postponed text = %q, want the unchanged %q", edit.Text, wantText)
	}

	items := []domain.ReminderMessageItem{
		{IntakeID: firstIntake.ID, Position: 0, MedName: first.Name},
		{IntakeID: secondIntake.ID, Position: 1, MedName: second.Name},
	}
	if wantRows := rcRows(texts, seed.MessageID, items...); !reflect.DeepEqual(edit.Inline, wantRows) {
		t.Fatalf("postponed keyboard = %+v, want %+v", edit.Inline, wantRows)
	}

	wantCutoff := now.Add(rcCutoff)
	for _, intake := range []domain.Intake{firstIntake, secondIntake} {
		after := rcIntakeAfter(t, tb, intake.ID)
		if after.MissedCutoffAt == nil || after.MissedCutoffAt.Sub(wantCutoff).Abs() > rcTolerance {
			t.Fatalf("cutoff of intake %d = %v, want %v", intake.ID, after.MissedCutoffAt, wantCutoff)
		}
	}

	for _, intake := range []domain.Intake{firstIntake, secondIntake} {
		if status := rcRepeatStatus(t, tb, intake); status != domain.ReminderCancelled {
			t.Fatalf("repeat of intake %d = %q, want cancelled", intake.ID, status)
		}
	}

	if due := rcDue(t, tb, now); len(due) != 0 {
		t.Fatalf("due reminders after the snooze = %+v, want the seeded repeats cancelled", due)
	}

	due := rcDue(t, tb, now.Add(rcTen*time.Minute+rcTolerance))
	if len(due) != 2 {
		t.Fatalf("snooze reminders = %+v, want one per open intake", due)
	}

	for _, item := range due {
		if item.Kind != domain.ReminderSnooze || item.FireAt.Sub(now.Add(rcTen*time.Minute)).Abs() > rcTolerance {
			t.Fatalf("snoozed reminder = %+v, want a snooze at %v", item, now.Add(rcTen*time.Minute))
		}
	}
}

func TestReminderSnoozeForThirtyAndHour(t *testing.T) {
	cases := []struct {
		name    string
		want    string
		minutes int
	}{
		{
			name:    "thirty",
			minutes: rcThirty,
			want:    fmt.Sprintf(messages.ReminderRU().ToastSnoozed, messages.FormatInRU(rcThirty)),
		},
		{
			name:    "hour",
			minutes: rcHour,
			want:    fmt.Sprintf(messages.ReminderRU().ToastSnoozed, messages.FormatInRU(rcHour)),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := rcBot(t)
			med := rcMedication(t, tb, "Метформин", rcFirstHour)
			intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakePending, nil)
			seed := rcMessage(t, tb, rcTelegramID, intake)

			tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderSnoozeFor(seed.MessageID, tc.minutes)))

			requireToasts(t, tb, tc.want)
		})
	}
}

func TestReminderRedrawsEveryMessageOfIntake(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	loc := moscow(t)

	med := rcMedication(t, tb, "Метформин", rcFirstHour)
	intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakePending, nil)
	first := rcMessage(t, tb, rcTelegramID, intake)
	rcMessage(t, tb, rcSecondTelegramID, intake)

	tb.Do(tb.Press(tb.ChatID, first.TelegramID, messages.CBReminderOK(first.MessageID, intake.ID)))

	requireToasts(t, tb, texts.ToastTaken)

	closed := rcIntakeAfter(t, tb, intake.ID)
	want := fmt.Sprintf(texts.ItemTaken, med.Name, closed.ResolvedAt.In(loc).Format(clockLayout))

	edits := tb.Edits()
	if len(edits) != 2 {
		t.Fatalf("edits = %+v, want one per message", edits)
	}

	seen := make(map[int]bool, 2)
	for _, edit := range edits {
		seen[edit.MessageID] = true

		if !strings.Contains(edit.Text, want) {
			t.Fatalf("redrawn message %d = %q, want %q", edit.MessageID, edit.Text, want)
		}
	}

	if len(seen) != 2 || !seen[rcTelegramID] || !seen[rcSecondTelegramID] {
		t.Fatalf("redrawn messages = %v, want both %d and %d", seen, rcTelegramID, rcSecondTelegramID)
	}
}

func TestReminderEarlyRejectsSnooze(t *testing.T) {
	cases := []struct {
		data func(rcSeed) string
		name string
	}{
		{name: "snooze menu", data: func(seed rcSeed) string { return messages.CBReminderSnooze(seed.MessageID) }},
		{name: "snooze duration", data: func(seed rcSeed) string {
			return messages.CBReminderSnoozeFor(seed.MessageID, rcTen)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := rcBot(t)
			texts := messages.ReminderRU()

			med := rcMedication(t, tb, "Метформин", rcFirstHour)
			intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakePending, nil)
			seed := rcMessageWithKind(t, tb, domain.ReminderEarly, rcTelegramID, intake)

			tb.Do(tb.Press(tb.ChatID, seed.TelegramID, tc.data(seed)))

			requireToasts(t, tb, texts.ToastStale)

			if edits := tb.Edits(); len(edits) != 0 {
				t.Fatalf("edits = %+v, want none", edits)
			}

			if sent := tb.Sent(); len(sent) != 0 {
				t.Fatalf("sent = %+v, want none", sent)
			}

			if after := rcIntakeAfter(t, tb, intake.ID); after.Status != domain.IntakePending {
				t.Fatalf("intake = %+v, want unchanged", after)
			}

			if due := rcDue(t, tb, tb.now().Add(2*time.Hour)); len(due) != 0 {
				t.Fatalf("reminders = %+v, want none", due)
			}
		})
	}
}

func TestReminderSkipRedrawsWhenItemBecameMissed(t *testing.T) {
	tb := rcBot(t)
	texts := messages.ReminderRU()
	now := tb.now()

	stale := rcMedication(t, tb, "Метформин", rcFirstHour)
	kept := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
	staleIntake := rcIntakeAt(t, tb, stale, rcFirstHour, now, domain.IntakePending, nil)
	keptIntake := rcIntakeAt(t, tb, kept, rcSecondHour, now.Add(24*time.Hour), domain.IntakePending, nil)
	seed := rcMessageWithKind(t, tb, domain.ReminderEarly, rcTelegramID, staleIntake, keptIntake)
	snapshot := rcMessageAt(t, tb, seed.MessageID)

	if _, err := tb.Store.MarkOverdueIntakesMissed(context.Background(), now.Add(13*time.Hour)); err != nil {
		t.Fatalf("mark overdue intakes missed: %v", err)
	}

	if after := rcIntakeAfter(t, tb, staleIntake.ID); after.Status != domain.IntakeMissed {
		t.Fatalf("overdue intake = %+v, want missed", after)
	}

	err := tb.reminderCloseOpen(
		context.Background(),
		telego.CallbackQuery{ID: callbackQueryID},
		texts,
		snapshot,
		domain.IntakeSkipped,
		texts.ToastSkipped,
	)
	if err != nil {
		t.Fatalf("close open items: %v", err)
	}

	requireToasts(t, tb, texts.ToastSkipped)

	if after := rcIntakeAfter(t, tb, keptIntake.ID); after.Status != domain.IntakeSkipped {
		t.Fatalf("remaining intake = %+v, want skipped", after)
	}

	edit := rcSingleEdit(t, tb, rcTelegramID)
	if !strings.Contains(edit.Text, fmt.Sprintf(texts.ItemMissed, stale.Name)) {
		t.Fatalf("redrawn text %q has no missed line for %q", edit.Text, stale.Name)
	}

	if !strings.Contains(edit.Text, fmt.Sprintf(texts.ItemSkipped, kept.Name)) {
		t.Fatalf("redrawn text %q has no skipped line for %q", edit.Text, kept.Name)
	}
}

func TestReminderStaleWithoutOpenItems(t *testing.T) {
	cases := []struct {
		data func(rcSeed) string
		name string
	}{
		{name: "all", data: func(seed rcSeed) string { return messages.CBReminderAll(seed.MessageID) }},
		{name: "skip", data: func(seed rcSeed) string { return messages.CBReminderSkip(seed.MessageID) }},
		{name: "snooze", data: func(seed rcSeed) string { return messages.CBReminderSnooze(seed.MessageID) }},
		{name: "snooze for", data: func(seed rcSeed) string {
			return messages.CBReminderSnoozeFor(seed.MessageID, rcTen)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := rcBot(t)
			texts := messages.ReminderRU()

			first := rcMedication(t, tb, "Метформин", rcFirstHour)
			second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
			taken := rcIntake(t, tb, first, rcFirstHour, domain.IntakeTaken, nil)
			skipped := rcIntake(t, tb, second, rcSecondHour, domain.IntakeSkipped, nil)
			seed := rcMessage(t, tb, rcTelegramID, taken, skipped)

			tb.Do(tb.Press(tb.ChatID, seed.TelegramID, tc.data(seed)))

			requireToasts(t, tb, texts.ToastStale)

			if edits := tb.Edits(); len(edits) != 0 {
				t.Fatalf("edits = %+v, want none", edits)
			}

			if sent := tb.Sent(); len(sent) != 0 {
				t.Fatalf("sent = %+v, want none", sent)
			}

			if after := rcIntakeAfter(t, tb, taken.ID); after.Status != domain.IntakeTaken {
				t.Fatalf("taken intake = %+v, want unchanged", after)
			}

			if after := rcIntakeAfter(t, tb, skipped.ID); after.Status != domain.IntakeSkipped {
				t.Fatalf("skipped intake = %+v, want unchanged", after)
			}

			if due := rcDue(t, tb, tb.now().Add(time.Hour)); len(due) != 0 {
				t.Fatalf("reminders = %+v, want none", due)
			}
		})
	}
}

func TestReminderRejectsForeignAndStaleCallbacks(t *testing.T) {
	t.Run("another chat", func(t *testing.T) {
		tb := rcBot(t)
		tb.NewUser(rcOtherChatID)

		foreignMed := tb.SeedMed(domain.Medication{
			ChatID:     rcOtherChatID,
			Name:       "Ибупрофен",
			DayPattern: domain.DayPatternEveryDay,
			Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: rcFirstHour}}},
		})
		foreign := rcIntake(t, tb, foreignMed, rcFirstHour, domain.IntakePending, nil)
		seed := rcMessage(t, tb, rcTelegramID, foreign)

		tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderAll(seed.MessageID)))

		requireToasts(t, tb, messages.ReminderRU().ToastStale)

		if edits := tb.Edits(); len(edits) != 0 {
			t.Fatalf("edits = %+v, want none", edits)
		}

		if after := rcIntakeAfter(t, tb, foreign.ID); after.Status != domain.IntakeNotified {
			t.Fatalf("foreign intake = %+v, want unchanged", after)
		}
	})

	t.Run("intake not in the message", func(t *testing.T) {
		tb := rcBot(t)
		texts := messages.ReminderRU()

		first := rcMedication(t, tb, "Метформин", rcFirstHour)
		second := rcMedication(t, tb, "Аторвастатин", rcSecondHour)
		listed := rcIntake(t, tb, first, rcFirstHour, domain.IntakePending, nil)
		other := rcIntake(t, tb, second, rcSecondHour, domain.IntakePending, nil)
		seed := rcMessage(t, tb, rcTelegramID, listed)

		tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderOK(seed.MessageID, other.ID)))

		requireToasts(t, tb, texts.ToastStale)

		if edits := tb.Edits(); len(edits) != 0 {
			t.Fatalf("edits = %+v, want none", edits)
		}

		if after := rcIntakeAfter(t, tb, other.ID); after.Status != domain.IntakePending {
			t.Fatalf("unlisted intake = %+v, want unchanged", after)
		}

		if after := rcIntakeAfter(t, tb, listed.ID); after.Status != domain.IntakeNotified {
			t.Fatalf("listed intake = %+v, want unchanged", after)
		}
	})

	t.Run("unknown message", func(t *testing.T) {
		tb := rcBot(t)
		med := rcMedication(t, tb, "Метформин", rcFirstHour)
		intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakePending, nil)
		seed := rcMessage(t, tb, rcTelegramID, intake)

		tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderAll(rcUnknownMessageID)))

		requireToasts(t, tb, messages.ReminderRU().ToastStale)

		if edits := tb.Edits(); len(edits) != 0 {
			t.Fatalf("edits = %+v, want none", edits)
		}

		if after := rcIntakeAfter(t, tb, intake.ID); after.Status != domain.IntakeNotified {
			t.Fatalf("intake = %+v, want unchanged", after)
		}
	})

	t.Run("bad snooze duration", func(t *testing.T) {
		tb := rcBot(t)
		med := rcMedication(t, tb, "Метформин", rcFirstHour)
		intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakePending, nil)
		seed := rcMessage(t, tb, rcTelegramID, intake)

		tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderSnoozeFor(seed.MessageID, rcBadSnooze)))

		requireToasts(t, tb, messages.ReminderRU().ToastStale)

		if edits := tb.Edits(); len(edits) != 0 {
			t.Fatalf("edits = %+v, want none", edits)
		}

		if due := rcDue(t, tb, tb.now().Add(time.Hour)); len(due) != 0 {
			t.Fatalf("reminders = %+v, want none", due)
		}
	})

	t.Run("unsent message", func(t *testing.T) {
		tb := rcBot(t)
		med := rcMedication(t, tb, "Метформин", rcFirstHour)
		intake := rcIntake(t, tb, med, rcFirstHour, domain.IntakePending, nil)
		seed := rcMessage(t, tb, 0, intake)

		tb.Do(tb.Press(tb.ChatID, seed.TelegramID, messages.CBReminderAll(seed.MessageID)))

		requireToasts(t, tb, messages.ReminderRU().ToastStale)

		if edits := tb.Edits(); len(edits) != 0 {
			t.Fatalf("edits = %+v, want none", edits)
		}

		if after := rcIntakeAfter(t, tb, intake.ID); after.Status != domain.IntakeNotified {
			t.Fatalf("intake = %+v, want unchanged", after)
		}
	})
}
