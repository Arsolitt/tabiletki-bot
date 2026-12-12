package storage

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestEnsureReminderIsIdempotent(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	fireAt := time.Date(2026, 12, 10, 8, 45, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning)
	intakeID := remSeedIntake(t, store, testChatID, medID, seedClockMorning, "", domain.IntakePending)

	input := domain.Reminder{
		ChatID:      testChatID,
		IntakeID:    intakeID,
		Kind:        domain.ReminderEarly,
		LeadMinutes: testLead,
		FireAt:      fireAt,
		Status:      domain.ReminderScheduled,
	}
	first, inserted, err := store.EnsureReminder(ctx, input)
	if err != nil {
		t.Fatalf("insert reminder: %v", err)
	}
	if !inserted {
		t.Fatal("first materialization reported no insert")
	}
	if first.ID == 0 || first.IntakeID != intakeID || first.Kind != domain.ReminderEarly {
		t.Fatalf("stored reminder = %+v", first)
	}
	if first.Status != domain.ReminderScheduled || first.LeadMinutes != testLead {
		t.Fatalf("stored reminder = %+v", first)
	}
	if !first.FireAt.Equal(fireAt) {
		t.Fatalf("fire at = %s, want %s", first.FireAt, fireAt)
	}

	second, inserted, err := store.EnsureReminder(ctx, input)
	if err != nil {
		t.Fatalf("repeat materialization: %v", err)
	}
	if inserted {
		t.Fatal("second materialization reported an insert")
	}
	if second.ID != first.ID {
		t.Fatalf("stored id = %d, want %d", second.ID, first.ID)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM reminders WHERE intake_id = ?", intakeID); got != 1 {
		t.Fatalf("reminder rows = %d, want 1", got)
	}

	snooze := domain.Reminder{
		ChatID:        testChatID,
		IntakeID:      intakeID,
		Kind:          domain.ReminderSnooze,
		FireAt:        fireAt.Add(time.Hour),
		Status:        domain.ReminderScheduled,
		SnoozeGroupID: 1,
	}
	snoozeFirst, inserted, err := store.EnsureReminder(ctx, snooze)
	if err != nil {
		t.Fatalf("insert snooze reminder: %v", err)
	}
	if !inserted || snoozeFirst.ID == 0 {
		t.Fatalf("first snooze insert = %+v, inserted %v", snoozeFirst, inserted)
	}
	snoozeSecond, inserted, err := store.EnsureReminder(ctx, snooze)
	if err != nil {
		t.Fatalf("repeat snooze insert: %v", err)
	}
	if !inserted {
		t.Fatal("second snooze insert reported no insert")
	}
	if snoozeSecond.ID == snoozeFirst.ID {
		t.Fatal("second snooze insert reused the first row")
	}
	if got := countRows(t, store,
		"SELECT COUNT(*) FROM reminders WHERE intake_id = ? AND kind = ?",
		intakeID, string(domain.ReminderSnooze)); got != 2 {
		t.Fatalf("snooze rows = %d, want 2", got)
	}
}

func TestListDueReminders(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	seedUser(t, store, otherChatID)
	execSeed(t, store, "UPDATE users SET delivery_status = ? WHERE chat_id = ?",
		string(domain.DeliveryBlocked), otherChatID)

	activeMed := remSeedMed(t, store, testChatID, "Аторвастатин", "после еды", seedClockMorning, seedClockEvening)
	dueIntake := remSeedIntake(t, store, testChatID, activeMed, seedClockMorning, "1 таблетка",
		domain.IntakePending)
	cancelledIntake := remSeedIntake(
		t,
		store,
		testChatID,
		activeMed,
		seedClockEvening,
		"",
		domain.IntakePending,
	)
	remSeedReminder(t, store, testChatID, dueIntake, domain.ReminderFinal, 0, 0, now.Add(-30*time.Minute),
		domain.ReminderScheduled)
	remSeedReminder(t, store, testChatID, dueIntake, domain.ReminderEarly, 30, 0, now.Add(time.Hour),
		domain.ReminderScheduled)
	remSeedReminder(t, store, testChatID, cancelledIntake, domain.ReminderFinal, 0, 0, now.Add(-20*time.Minute),
		domain.ReminderCancelled)

	secondMed := remSeedMed(t, store, testChatID, "Витамин D", "", seedClockMorning, seedClockEvening)
	takenIntake := remSeedIntake(t, store, testChatID, secondMed, seedClockMorning, "", domain.IntakeTaken)
	remSeedReminder(t, store, testChatID, takenIntake, domain.ReminderFinal, 0, 0, now.Add(-10*time.Minute),
		domain.ReminderScheduled)
	notifiedIntake := remSeedIntake(t, store, testChatID, secondMed, seedClockEvening, "", domain.IntakeNotified)
	remSeedReminder(t, store, testChatID, notifiedIntake, domain.ReminderFinal, 0, 0, now.Add(-40*time.Minute),
		domain.ReminderScheduled)

	pausedMed := remSeedMed(t, store, testChatID, "Магний", "", seedClockMorning)
	execSeed(t, store, "UPDATE medications SET status = ? WHERE id = ?", string(domain.MedStatusPaused), pausedMed)
	pausedIntake := remSeedIntake(t, store, testChatID, pausedMed, seedClockMorning, "", domain.IntakePending)
	remSeedReminder(t, store, testChatID, pausedIntake, domain.ReminderFinal, 0, 0, now.Add(-10*time.Minute),
		domain.ReminderScheduled)

	blockedMed := remSeedMed(t, store, otherChatID, "Омепразол", "утром", seedClockMorning)
	blockedIntake := remSeedIntake(
		t,
		store,
		otherChatID,
		blockedMed,
		seedClockMorning,
		"",
		domain.IntakePending,
	)
	remSeedReminder(t, store, otherChatID, blockedIntake, domain.ReminderEarly, testLead, 0, now.Add(-10*time.Minute),
		domain.ReminderScheduled)

	due, err := store.ListDueReminders(ctx, now)
	if err != nil {
		t.Fatalf("list due reminders: %v", err)
	}
	if len(due) != 3 {
		t.Fatalf("due reminders = %d, want 3: %+v", len(due), due)
	}
	byIntake := make(map[int64]domain.DueReminder, len(due))
	for _, row := range due {
		byIntake[row.IntakeID] = row
	}

	first, ok := byIntake[dueIntake]
	if !ok {
		t.Fatal("reminder of a pending intake is missing")
	}
	if first.ReminderID == 0 || first.IntakeID != dueIntake || first.ChatID != testChatID {
		t.Fatalf("first due row = %+v", first)
	}
	if first.Kind != domain.ReminderFinal || first.LeadMinutes != 0 {
		t.Fatalf("first due row = %+v", first)
	}
	if first.MedicationID != activeMed || first.MedName != "Аторвастатин" || first.Note != "после еды" {
		t.Fatalf("first due row = %+v", first)
	}
	if first.Dose != "1 таблетка" {
		t.Fatalf("dose = %q, want %q", first.Dose, "1 таблетка")
	}
	if first.Timezone != testTimezone || first.DeliveryStatus != domain.DeliveryOK {
		t.Fatalf("first due row = %+v", first)
	}
	if first.IntakeClock != (domain.LocalTime{Hour: 9}) {
		t.Fatalf("clock = %v, want 09:00", first.IntakeClock)
	}
	if first.LocalDate != (domain.LocalDate{Year: 2026, Month: 12, Day: 10}) {
		t.Fatalf("date = %v", first.LocalDate)
	}
	wantScheduled := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	if !first.ScheduledAt.Equal(wantScheduled) {
		t.Fatalf("scheduled at = %s, want %s", first.ScheduledAt, wantScheduled)
	}
	if !first.FireAt.Equal(now.Add(-30 * time.Minute)) {
		t.Fatalf("fire at = %s", first.FireAt)
	}

	if _, found := byIntake[notifiedIntake]; !found {
		t.Fatal("reminder of a notified intake is missing")
	}

	blocked, ok := byIntake[blockedIntake]
	if !ok {
		t.Fatal("reminder of a blocked user is missing")
	}
	if blocked.ChatID != otherChatID || blocked.DeliveryStatus != domain.DeliveryBlocked {
		t.Fatalf("blocked due row = %+v", blocked)
	}

	for index := 1; index < len(due); index++ {
		if due[index].FireAt.Before(due[index-1].FireAt) {
			t.Fatalf("rows are not ordered by fire time: %s then %s", due[index-1].FireAt, due[index].FireAt)
		}
	}

	for _, excluded := range []int64{takenIntake, pausedIntake, cancelledIntake} {
		if row, found := byIntake[excluded]; found {
			t.Fatalf("excluded intake %d was returned: %+v", excluded, row)
		}
	}
}

func TestListDueRemindersCarriesTheLocalDate(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning, seedClockEvening)

	today := seedIntake(t, store, medID, testChatID, seedDate, seedClockMorning)
	tomorrow := seedIntake(t, store, medID, testChatID, "2026-12-11", seedClockMorning)
	remSeedReminder(t, store, testChatID, today, domain.ReminderFinal, 0, 0, now.Add(-time.Minute),
		domain.ReminderScheduled)
	remSeedReminder(t, store, testChatID, tomorrow, domain.ReminderFinal, 0, 0, now.Add(-time.Minute),
		domain.ReminderScheduled)

	due, err := store.ListDueReminders(ctx, now)
	if err != nil {
		t.Fatalf("list due reminders: %v", err)
	}
	if len(due) != 2 {
		t.Fatalf("due reminders = %d, want 2: %+v", len(due), due)
	}

	for _, row := range due {
		want := domain.LocalDate{Year: 2026, Month: 12, Day: 11}
		if row.IntakeID == today {
			want = domain.LocalDate{Year: 2026, Month: 12, Day: 10}
		}
		if row.LocalDate != want {
			t.Fatalf("intake %d: local date = %v, want %v", row.IntakeID, row.LocalDate, want)
		}
	}
}

func TestSetRemindersStatusChangesScheduledOnly(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning)
	intakeID := remSeedIntake(t, store, testChatID, medID, seedClockMorning, "", domain.IntakePending)

	scheduled := remSeedReminder(t, store, testChatID, intakeID, domain.ReminderEarly, testLead, 0, now,
		domain.ReminderScheduled)
	sent := remSeedReminder(t, store, testChatID, intakeID, domain.ReminderFinal, 0, 0, now,
		domain.ReminderSent)
	cancelled := remSeedReminder(t, store, testChatID, intakeID, domain.ReminderRepeat, 0, 1, now,
		domain.ReminderCancelled)

	if err := store.SetRemindersStatus(
		ctx,
		[]int64{scheduled, sent, cancelled},
		domain.ReminderExpired,
		now,
	); err != nil {
		t.Fatalf("set statuses: %v", err)
	}
	if got := remLoadReminder(t, store, scheduled).Status; got != domain.ReminderExpired {
		t.Fatalf("scheduled row status = %q, want expired", got)
	}
	if got := remLoadReminder(t, store, sent).Status; got != domain.ReminderSent {
		t.Fatalf("sent row status = %q, want sent", got)
	}
	if got := remLoadReminder(t, store, cancelled).Status; got != domain.ReminderCancelled {
		t.Fatalf("cancelled row status = %q, want cancelled", got)
	}

	if err := store.SetRemindersStatus(ctx, nil, domain.ReminderCancelled, now); err != nil {
		t.Fatalf("empty status change: %v", err)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM reminders WHERE status = ?",
		string(domain.ReminderCancelled)); got != 1 {
		t.Fatalf("cancelled rows = %d, want 1", got)
	}
}

func TestCommitFinalMessage(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	cutoff := now.Add(30 * time.Minute)
	seedUser(t, store, testChatID)
	medOne := remSeedMed(t, store, testChatID, "Аторвастатин", "после еды", seedClockMorning)
	medTwo := remSeedMed(t, store, testChatID, "Витамин D", "", seedClockMorning)
	intakeOne := remSeedIntake(t, store, testChatID, medOne, seedClockMorning, "1 таблетка",
		domain.IntakePending)
	intakeTwo := remSeedIntake(t, store, testChatID, medTwo, seedClockMorning, "2 капли",
		domain.IntakePending)
	execSeed(t, store, "UPDATE intakes SET missed_cutoff_at = ? WHERE id = ?",
		fmtTime(now.Add(2*time.Hour)), intakeOne)
	execSeed(t, store, "UPDATE intakes SET missed_cutoff_at = ? WHERE id = ?",
		fmtTime(now.Add(-time.Hour)), intakeTwo)

	scheduledAt := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	msg := domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderFinal,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: scheduledAt,
		CreatedAt:   now,
		Items: []domain.ReminderMessageItem{
			{
				IntakeID:       intakeOne,
				Position:       0,
				MedName:        "Аторвастатин",
				Dose:           "1 таблетка",
				Note:           "после еды",
				IsLastInCourse: true,
			},
			{IntakeID: intakeTwo, Position: 1, MedName: "Витамин D", Dose: "2 капли"},
		},
	}
	messageID, err := store.CreateReminderMessage(ctx, msg)
	if err != nil {
		t.Fatalf("create reminder message: %v", err)
	}
	telegramID, deliveredAt := remMessageState(t, store, messageID)
	if telegramID != 0 || deliveredAt != nil {
		t.Fatalf("fresh message telegram id = %d, delivered = %v", telegramID, deliveredAt)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM reminder_message_items WHERE message_id = ?",
		messageID); got != len(msg.Items) {
		t.Fatalf("message items = %d, want %d", got, len(msg.Items))
	}

	remOne := remSeedReminder(t, store, testChatID, intakeOne, domain.ReminderFinal, 0, 0, now,
		domain.ReminderScheduled)
	remTwo := remSeedReminder(t, store, testChatID, intakeTwo, domain.ReminderFinal, 0, 0, now,
		domain.ReminderScheduled)
	repeats := []domain.Reminder{
		{ChatID: testChatID, IntakeID: intakeOne, Kind: domain.ReminderRepeat, RepeatIndex: 1,
			FireAt: now.Add(15 * time.Minute)},
		{ChatID: testChatID, IntakeID: intakeOne, Kind: domain.ReminderRepeat, RepeatIndex: 2,
			FireAt: now.Add(30 * time.Minute)},
		{ChatID: testChatID, IntakeID: intakeOne, Kind: domain.ReminderRepeat, RepeatIndex: 3,
			FireAt: now.Add(45 * time.Minute)},
	}
	commit := CommitSent{
		MessageID:   messageID,
		TelegramID:  777,
		Kind:        domain.ReminderFinal,
		ReminderIDs: []int64{remOne, remTwo},
		IntakeIDs:   []int64{intakeOne, intakeTwo},
		Repeats:     repeats,
		Cutoff:      cutoff,
		SentAt:      now,
	}
	if err := store.CommitReminderSent(ctx, commit); err != nil {
		t.Fatalf("commit reminder sent: %v", err)
	}

	telegramID, deliveredAt = remMessageState(t, store, messageID)
	if telegramID != 777 {
		t.Fatalf("telegram id = %d, want 777", telegramID)
	}
	if deliveredAt == nil || !deliveredAt.Equal(now) {
		t.Fatalf("delivered at = %v, want %s", deliveredAt, now)
	}

	for _, id := range commit.ReminderIDs {
		state := remLoadReminder(t, store, id)
		if state.Status != domain.ReminderSent {
			t.Fatalf("reminder %d status = %q, want sent", id, state.Status)
		}
		if state.SentAt == nil || !state.SentAt.Equal(now) {
			t.Fatalf("reminder %d sent at = %v", id, state.SentAt)
		}
		if state.MessageID == nil || *state.MessageID != messageID {
			t.Fatalf("reminder %d message id = %v", id, state.MessageID)
		}
	}

	firstIntake := remLoadIntake(t, store, intakeOne)
	if firstIntake.Status != domain.IntakeNotified {
		t.Fatalf("intake %d status = %q, want notified", intakeOne, firstIntake.Status)
	}
	if firstIntake.NotifiedAt == nil || !firstIntake.NotifiedAt.Equal(now) {
		t.Fatalf("intake %d notified at = %v", intakeOne, firstIntake.NotifiedAt)
	}
	if firstIntake.Cutoff == nil || !firstIntake.Cutoff.Equal(now.Add(2*time.Hour)) {
		t.Fatalf("intake %d cutoff = %v, want the later stored value", intakeOne, firstIntake.Cutoff)
	}

	secondIntake := remLoadIntake(t, store, intakeTwo)
	if secondIntake.Cutoff == nil || !secondIntake.Cutoff.Equal(cutoff) {
		t.Fatalf("intake %d cutoff = %v, want %s", intakeTwo, secondIntake.Cutoff, cutoff)
	}

	for index, repeat := range repeats {
		var id int64
		row := store.db.QueryRowContext(ctx,
			"SELECT id FROM reminders WHERE intake_id = ? AND kind = ? AND repeat_index = ?",
			intakeOne, string(domain.ReminderRepeat), repeat.RepeatIndex)
		if err := row.Scan(&id); err != nil {
			t.Fatalf("repeat %d missing: %v", index, err)
		}
		state := remLoadReminder(t, store, id)
		if state.Status != domain.ReminderScheduled {
			t.Fatalf("repeat %d status = %q, want scheduled", index, state.Status)
		}
		if !state.FireAt.Equal(repeat.FireAt) {
			t.Fatalf("repeat %d fire at = %s, want %s", index, state.FireAt, repeat.FireAt)
		}
	}
}

func TestCommitEarlyLeavesIntakesPending(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning)
	intakeID := remSeedIntake(t, store, testChatID, medID, seedClockMorning, "", domain.IntakePending)

	messageID, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
		Items:       []domain.ReminderMessageItem{{IntakeID: intakeID, Position: 0, MedName: "Аторвастатин"}},
	})
	if err != nil {
		t.Fatalf("create early message: %v", err)
	}
	reminderID := remSeedReminder(t, store, testChatID, intakeID, domain.ReminderEarly, testLead, 0, now,
		domain.ReminderScheduled)

	err = store.CommitReminderSent(ctx, CommitSent{
		MessageID:   messageID,
		TelegramID:  321,
		Kind:        domain.ReminderEarly,
		ReminderIDs: []int64{reminderID},
		IntakeIDs:   []int64{intakeID},
		Cutoff:      now.Add(time.Hour),
		SentAt:      now,
	})
	if err != nil {
		t.Fatalf("commit early message: %v", err)
	}

	intake := remLoadIntake(t, store, intakeID)
	if intake.Status != domain.IntakePending {
		t.Fatalf("intake status = %q, want pending", intake.Status)
	}
	if intake.NotifiedAt != nil {
		t.Fatalf("intake notified at = %v, want nil", intake.NotifiedAt)
	}
	if intake.Cutoff != nil {
		t.Fatalf("intake cutoff = %v, want nil", intake.Cutoff)
	}
	if state := remLoadReminder(t, store, reminderID); state.Status != domain.ReminderSent {
		t.Fatalf("reminder status = %q, want sent", state.Status)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM reminders WHERE kind = ?",
		string(domain.ReminderRepeat)); got != 0 {
		t.Fatalf("repeat rows = %d, want 0", got)
	}
}

func TestCommitRejectsDuplicateTelegramMessage(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)

	first, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create first message: %v", err)
	}
	second, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create second message: %v", err)
	}

	commit := CommitSent{
		MessageID:  first,
		TelegramID: 909,
		Kind:       domain.ReminderEarly,
		Cutoff:     now,
		SentAt:     now,
	}
	if err := store.CommitReminderSent(ctx, commit); err != nil {
		t.Fatalf("commit first message: %v", err)
	}
	commit.MessageID = second
	if err := store.CommitReminderSent(ctx, commit); err == nil {
		t.Fatal("committing a second message with the same telegram id succeeded")
	}
	if telegramID, deliveredAt := remMessageState(t, store, second); telegramID != 0 || deliveredAt != nil {
		t.Fatalf("failed commit stored telegram id = %d, delivered = %v", telegramID, deliveredAt)
	}
}

func TestGetReminderMessageTracksLiveItems(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medOne := remSeedMed(t, store, testChatID, "Аторвастатин", "после еды", seedClockMorning)
	medTwo := remSeedMed(t, store, testChatID, "Витамин D", "", seedClockMorning)
	intakeOne := remSeedIntake(t, store, testChatID, medOne, seedClockMorning, "1 таблетка",
		domain.IntakePending)
	intakeTwo := remSeedIntake(t, store, testChatID, medTwo, seedClockMorning, "2 капли",
		domain.IntakePending)

	messageID, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderFinal,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
		Items: []domain.ReminderMessageItem{
			{IntakeID: intakeTwo, Position: 1, MedName: "Витамин D", Dose: "2 капли"},
			{
				IntakeID:       intakeOne,
				Position:       0,
				MedName:        "Аторвастатин",
				Dose:           "1 таблетка",
				Note:           "после еды",
				IsLastInCourse: true,
			},
		},
	})
	if err != nil {
		t.Fatalf("create message: %v", err)
	}

	msg, err := store.GetReminderMessage(ctx, messageID)
	if err != nil {
		t.Fatalf("get message: %v", err)
	}
	if len(msg.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(msg.Items))
	}
	if msg.Items[0].IntakeID != intakeOne || msg.Items[1].IntakeID != intakeTwo {
		t.Fatalf("items are not in position order: %+v", msg.Items)
	}
	if !msg.Items[0].IsLastInCourse || msg.Items[0].Note != "после еды" {
		t.Fatalf("first item = %+v", msg.Items[0])
	}
	if msg.Items[0].IntakeStatus != domain.IntakePending {
		t.Fatalf("first item status = %q, want pending", msg.Items[0].IntakeStatus)
	}

	resolvedAt := now.Add(5 * time.Minute)
	execSeed(t, store, "UPDATE intakes SET status = ?, resolved_at = ? WHERE id = ?",
		string(domain.IntakeTaken), fmtTime(resolvedAt), intakeOne)

	msg, err = store.GetReminderMessage(ctx, messageID)
	if err != nil {
		t.Fatalf("get changed message: %v", err)
	}
	if msg.Items[0].IntakeStatus != domain.IntakeTaken {
		t.Fatalf("changed item status = %q, want taken", msg.Items[0].IntakeStatus)
	}
	if msg.Items[0].ResolvedAt == nil || !msg.Items[0].ResolvedAt.Equal(resolvedAt) {
		t.Fatalf("changed item resolved at = %v, want %s", msg.Items[0].ResolvedAt, resolvedAt)
	}

	execSeed(t, store, "DELETE FROM intakes WHERE id = ?", intakeOne)
	msg, err = store.GetReminderMessage(ctx, messageID)
	if err != nil {
		t.Fatalf("get message after intake deletion: %v", err)
	}
	if len(msg.Items) != 1 || msg.Items[0].IntakeID != intakeTwo {
		t.Fatalf("items after deletion = %+v", msg.Items)
	}

	if _, err := store.GetReminderMessage(ctx, messageID+1000); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown message error = %v, want not found", err)
	}
}

func TestMessagesWithIntakes(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning, seedClockEvening)
	intakeOne := remSeedIntake(t, store, testChatID, medID, seedClockMorning, "", domain.IntakePending)
	intakeTwo := remSeedIntake(t, store, testChatID, medID, seedClockEvening, "", domain.IntakePending)
	otherMed := remSeedMed(t, store, testChatID, "Витамин D", "", seedClockMorning)
	intakeThree := remSeedIntake(t, store, testChatID, otherMed, seedClockMorning, "",
		domain.IntakePending)

	sent, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderFinal,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
		Items: []domain.ReminderMessageItem{
			{IntakeID: intakeOne, Position: 0, MedName: "Аторвастатин"},
			{IntakeID: intakeTwo, Position: 1, MedName: "Аторвастатин"},
		},
	})
	if err != nil {
		t.Fatalf("create sent message: %v", err)
	}
	if err := store.CommitReminderSent(ctx, CommitSent{
		MessageID:  sent,
		TelegramID: 55,
		Kind:       domain.ReminderEarly,
		Cutoff:     now,
		SentAt:     now,
	}); err != nil {
		t.Fatalf("commit sent message: %v", err)
	}

	unsent, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderFinal,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
		Items:       []domain.ReminderMessageItem{{IntakeID: intakeThree, Position: 0, MedName: "Витамин D"}},
	})
	if err != nil {
		t.Fatalf("create unsent message: %v", err)
	}

	ids, err := store.MessagesWithIntakes(ctx, []int64{intakeOne, intakeTwo, intakeThree, intakeOne})
	if err != nil {
		t.Fatalf("messages with intakes: %v", err)
	}
	if len(ids) != 1 || ids[0] != sent {
		t.Fatalf("message ids = %v, want [%d]", ids, sent)
	}

	ids, err = store.MessagesWithIntakes(ctx, nil)
	if err != nil {
		t.Fatalf("messages with no intakes: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("message ids for empty input = %v", ids)
	}
	if unsent == sent {
		t.Fatal("the unsent message reused the sent row")
	}
}

func TestCreateSnoozeRejectsForeignIntake(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	fireAt := now.Add(10 * time.Minute)
	seedUser(t, store, testChatID)
	seedUser(t, store, otherChatID)
	otherMed := remSeedMed(t, store, otherChatID, "Витамин D", "", seedClockMorning)
	foreignIntake := remSeedIntake(t, store, otherChatID, otherMed, seedClockMorning, "",
		domain.IntakeNotified)
	foreignReminder := remSeedReminder(t, store, otherChatID, foreignIntake, domain.ReminderFinal, 0, 0,
		now, domain.ReminderScheduled)

	err := store.CreateSnooze(ctx, Snooze{
		ChatID:    testChatID,
		IntakeIDs: []int64{foreignIntake},
		FireAt:    fireAt,
		Now:       now,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("foreign intake error = %v, want %v", err, domain.ErrForbidden)
	}

	if status := medReminderStatus(t, store, foreignReminder); status != string(domain.ReminderScheduled) {
		t.Fatalf("foreign reminder status = %q, want %q", status, domain.ReminderScheduled)
	}

	if rows := countRows(t, store,
		"SELECT COUNT(*) FROM reminders WHERE kind = ?", string(domain.ReminderSnooze)); rows != 0 {
		t.Fatalf("snooze rows = %d, want 0", rows)
	}

	if intake := remLoadIntake(t, store, foreignIntake); intake.Cutoff != nil {
		t.Fatalf("foreign intake cutoff = %v, want nil", intake.Cutoff)
	}
}

func TestCommitReminderSentIsIdempotent(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning)
	intakeID := remSeedIntake(t, store, testChatID, medID, seedClockMorning, "", domain.IntakePending)

	messageID, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderFinal,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
		Items:       []domain.ReminderMessageItem{{IntakeID: intakeID, Position: 0, MedName: "Аторвастатин"}},
	})
	if err != nil {
		t.Fatalf("create reminder message: %v", err)
	}

	reminderID := remSeedReminder(t, store, testChatID, intakeID, domain.ReminderFinal, 0, 0, now,
		domain.ReminderScheduled)

	commit := CommitSent{
		MessageID:   messageID,
		TelegramID:  808,
		Kind:        domain.ReminderFinal,
		ReminderIDs: []int64{reminderID},
		IntakeIDs:   []int64{intakeID},
		Repeats: []domain.Reminder{
			{ChatID: testChatID, IntakeID: intakeID, Kind: domain.ReminderRepeat, RepeatIndex: 1,
				FireAt: now.Add(15 * time.Minute)},
		},
		Cutoff: now.Add(time.Hour),
		SentAt: now,
	}

	if err := store.CommitReminderSent(ctx, commit); err != nil {
		t.Fatalf("commit reminder sent: %v", err)
	}

	rows := countRows(t, store, "SELECT COUNT(*) FROM reminders")

	if err := store.CommitReminderSent(ctx, commit); err != nil {
		t.Fatalf("repeat commit: %v", err)
	}

	if again := countRows(t, store, "SELECT COUNT(*) FROM reminders"); again != rows {
		t.Fatalf("reminder rows = %d after repeat commit, want %d", again, rows)
	}

	state := remLoadReminder(t, store, reminderID)
	if state.Status != domain.ReminderSent {
		t.Fatalf("reminder status = %q, want sent", state.Status)
	}

	if state.SentAt == nil || !state.SentAt.Equal(now) {
		t.Fatalf("reminder sent at = %v, want %s", state.SentAt, now)
	}

	if intake := remLoadIntake(t, store, intakeID); intake.Status != domain.IntakeNotified {
		t.Fatalf("intake status = %q, want notified", intake.Status)
	}

	if telegramID, deliveredAt := remMessageState(t, store, messageID); telegramID != 808 ||
		deliveredAt == nil || !deliveredAt.Equal(now) {
		t.Fatalf("message telegram id = %d, delivered = %v", telegramID, deliveredAt)
	}
}

func TestCreateSnooze(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	fireAt := now.Add(10 * time.Minute)
	seedUser(t, store, testChatID)
	medID := remSeedMed(t, store, testChatID, "Аторвастатин", "", seedClockMorning, seedClockEvening)
	intakeOne := remSeedIntake(t, store, testChatID, medID, seedClockMorning, "", domain.IntakeNotified)
	intakeTwo := remSeedIntake(t, store, testChatID, medID, seedClockEvening, "", domain.IntakeNotified)
	otherMed := remSeedMed(t, store, testChatID, "Витамин D", "", seedClockMorning)
	controlIntake := remSeedIntake(t, store, testChatID, otherMed, seedClockMorning, "",
		domain.IntakePending)

	execSeed(t, store, "UPDATE intakes SET missed_cutoff_at = ? WHERE id = ?",
		fmtTime(fireAt.Add(2*time.Hour)), intakeOne)
	execSeed(t, store, "UPDATE intakes SET missed_cutoff_at = ? WHERE id = ?",
		fmtTime(fireAt.Add(-time.Hour)), intakeTwo)
	controlSnooze := remSeedReminder(t, store, testChatID, controlIntake, domain.ReminderSnooze, 0, 0,
		now.Add(-time.Hour), domain.ReminderScheduled)
	execSeed(t, store, "UPDATE reminders SET snooze_group_id = ? WHERE id = ?", 4, controlSnooze)
	remSeedReminder(t, store, testChatID, controlIntake, domain.ReminderFinal, 0, 0, now.Add(-time.Hour),
		domain.ReminderScheduled)

	firstRepeat := remSeedReminder(t, store, testChatID, intakeOne, domain.ReminderRepeat, 0, 1,
		now.Add(15*time.Minute), domain.ReminderScheduled)
	secondRepeat := remSeedReminder(t, store, testChatID, intakeTwo, domain.ReminderRepeat, 0, 1,
		now.Add(75*time.Minute), domain.ReminderScheduled)
	sentReminder := remSeedReminder(t, store, testChatID, intakeOne, domain.ReminderFinal, 0, 0, now,
		domain.ReminderSent)

	if err := store.CreateSnooze(ctx, Snooze{
		ChatID:    testChatID,
		IntakeIDs: []int64{intakeOne, intakeTwo},
		FireAt:    fireAt,
		Now:       now,
	}); err != nil {
		t.Fatalf("create snooze: %v", err)
	}

	for _, id := range []int64{firstRepeat, secondRepeat} {
		if state := remLoadReminder(t, store, id); state.Status != domain.ReminderCancelled {
			t.Fatalf("reminder %d status = %q, want cancelled", id, state.Status)
		}
	}
	if state := remLoadReminder(t, store, sentReminder); state.Status != domain.ReminderSent {
		t.Fatalf("sent reminder status = %q, want sent", state.Status)
	}
	if state := remLoadReminder(t, store, controlSnooze); state.Status != domain.ReminderScheduled {
		t.Fatalf("control reminder status = %q, want scheduled", state.Status)
	}

	snoozeCount := countRows(t, store,
		"SELECT COUNT(*) FROM reminders WHERE kind = ? AND intake_id IN (?, ?)",
		string(domain.ReminderSnooze), intakeOne, intakeTwo)
	if snoozeCount != 2 {
		t.Fatalf("snooze rows = %d, want 2", snoozeCount)
	}
	rows, err := store.db.QueryContext(ctx,
		"SELECT id FROM reminders WHERE kind = ? AND intake_id IN (?, ?) ORDER BY id",
		string(domain.ReminderSnooze), intakeOne, intakeTwo)
	if err != nil {
		t.Fatalf("query snooze rows: %v", err)
	}
	defer rows.Close()
	var snoozeIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan snooze row: %v", err)
		}
		snoozeIDs = append(snoozeIDs, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read snooze rows: %v", err)
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close snooze rows: %v", err)
	}
	for _, id := range snoozeIDs {
		state := remLoadReminder(t, store, id)
		if state.Group != 5 {
			t.Fatalf("snooze group = %d, want 5", state.Group)
		}
		if state.Lead != 0 || state.Repeat != 0 {
			t.Fatalf("snooze row lead = %d, repeat = %d", state.Lead, state.Repeat)
		}
		if state.Status != domain.ReminderScheduled {
			t.Fatalf("snooze row status = %q, want scheduled", state.Status)
		}
		if !state.FireAt.Equal(fireAt) {
			t.Fatalf("snooze fire at = %s, want %s", state.FireAt, fireAt)
		}
	}

	firstIntake := remLoadIntake(t, store, intakeOne)
	if firstIntake.Cutoff == nil || !firstIntake.Cutoff.Equal(fireAt.Add(2*time.Hour)) {
		t.Fatalf("later cutoff moved: %v", firstIntake.Cutoff)
	}
	secondIntake := remLoadIntake(t, store, intakeTwo)
	wantCutoff := fireAt.Add(domain.RepeatInterval)
	if secondIntake.Cutoff == nil || !secondIntake.Cutoff.Equal(wantCutoff) {
		t.Fatalf("missing cutoff = %v, want %s", secondIntake.Cutoff, wantCutoff)
	}
	if control := remLoadIntake(t, store, controlIntake); control.Cutoff != nil {
		t.Fatalf("control cutoff = %v, want nil", control.Cutoff)
	}
}

func TestPruneUnsentReminderMessages(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	seedUser(t, store, testChatID)

	old, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now.Add(-2 * time.Hour),
		CreatedAt:   now.Add(-2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create old message: %v", err)
	}
	fresh, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now,
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create fresh message: %v", err)
	}
	sent, err := store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      testChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: domain.LocalTime{Hour: 9},
		ScheduledAt: now.Add(-2 * time.Hour),
		CreatedAt:   now.Add(-2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create sent message: %v", err)
	}
	if err := store.CommitReminderSent(ctx, CommitSent{
		MessageID:  sent,
		TelegramID: 42,
		Kind:       domain.ReminderEarly,
		Cutoff:     now,
		SentAt:     now,
	}); err != nil {
		t.Fatalf("commit sent message: %v", err)
	}

	removed, err := store.PruneUnsentReminderMessages(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("prune messages: %v", err)
	}
	if removed != 1 {
		t.Fatalf("pruned = %d, want 1", removed)
	}
	for id, want := range map[int64]int{old: 0, fresh: 1, sent: 1} {
		got := countRows(t, store, "SELECT COUNT(*) FROM reminder_messages WHERE id = ?", id)
		if got != want {
			t.Fatalf("message %d rows = %d, want %d", id, got, want)
		}
	}
}

func remSeedMed(t *testing.T, s *Store, chatID int64, name, note string, clocks ...string) int64 {
	t.Helper()
	medID := seedMedication(t, s, chatID, clocks...)
	execSeed(t, s, "UPDATE medications SET name = ?, note = ? WHERE id = ?", name, note, medID)
	return medID
}

func remSeedIntake(
	t *testing.T,
	s *Store,
	chatID, medID int64,
	clock, dose string,
	status domain.IntakeStatus,
) int64 {
	t.Helper()
	intakeID := seedIntake(t, s, medID, chatID, seedDate, clock)
	execSeed(t, s, "UPDATE intakes SET dose = ?, status = ? WHERE id = ?",
		dose, string(status), intakeID)
	return intakeID
}

func remSeedReminder(
	t *testing.T,
	s *Store,
	chatID, intakeID int64,
	kind domain.ReminderKind,
	lead, repeatIndex int,
	fireAt time.Time,
	status domain.ReminderStatus,
) int64 {
	t.Helper()
	result, err := s.db.ExecContext(context.Background(),
		"INSERT INTO reminders (chat_id, intake_id, kind, lead_minutes, repeat_index, fire_at, status, "+
			"created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		chatID, intakeID, string(kind), lead, repeatIndex, fmtTime(fireAt), string(status), fmtTime(fireAt))
	if err != nil {
		t.Fatalf("seed reminder: %v", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("seed reminder id: %v", err)
	}
	return id
}

type remReminderState struct {
	SentAt    *time.Time
	MessageID *int64
	FireAt    time.Time
	Kind      domain.ReminderKind
	Status    domain.ReminderStatus
	ChatID    int64
	Group     int64
	Lead      int
	Repeat    int
}

func remLoadReminder(t *testing.T, s *Store, id int64) remReminderState {
	t.Helper()
	var (
		status, kind, fireAt string
		sentAt               sql.NullString
		messageID            sql.NullInt64
	)
	state := remReminderState{}
	row := s.db.QueryRowContext(context.Background(),
		"SELECT chat_id, kind, lead_minutes, repeat_index, fire_at, status, sent_at, message_id, "+
			"snooze_group_id FROM reminders WHERE id = ?", id)
	if err := row.Scan(&state.ChatID, &kind, &state.Lead, &state.Repeat, &fireAt, &status, &sentAt,
		&messageID, &state.Group); err != nil {
		t.Fatalf("load reminder %d: %v", id, err)
	}
	state.Kind = domain.ReminderKind(kind)
	state.Status = domain.ReminderStatus(status)
	state.FireAt = *remMustTime(t, fireAt)
	if sentAt.Valid {
		state.SentAt = remMustTime(t, sentAt.String)
	}
	if messageID.Valid {
		value := messageID.Int64
		state.MessageID = &value
	}
	return state
}

type remIntakeState struct {
	NotifiedAt *time.Time
	Cutoff     *time.Time
	Status     domain.IntakeStatus
}

func remLoadIntake(t *testing.T, s *Store, id int64) remIntakeState {
	t.Helper()
	var (
		status           string
		notified, cutoff sql.NullString
	)
	state := remIntakeState{}
	row := s.db.QueryRowContext(context.Background(),
		"SELECT status, notified_at, missed_cutoff_at FROM intakes WHERE id = ?", id)
	if err := row.Scan(&status, &notified, &cutoff); err != nil {
		t.Fatalf("load intake %d: %v", id, err)
	}
	state.Status = domain.IntakeStatus(status)
	if notified.Valid {
		state.NotifiedAt = remMustTime(t, notified.String)
	}
	if cutoff.Valid {
		state.Cutoff = remMustTime(t, cutoff.String)
	}
	return state
}

func remMessageState(t *testing.T, s *Store, id int64) (int, *time.Time) {
	t.Helper()
	var (
		telegramID int
		delivered  sql.NullString
	)
	row := s.db.QueryRowContext(context.Background(),
		"SELECT telegram_message_id, delivered_at FROM reminder_messages WHERE id = ?", id)
	if err := row.Scan(&telegramID, &delivered); err != nil {
		t.Fatalf("load message %d: %v", id, err)
	}
	var deliveredAt *time.Time
	if delivered.Valid {
		deliveredAt = remMustTime(t, delivered.String)
	}
	return telegramID, deliveredAt
}

func remMustTime(t *testing.T, value string) *time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}
	return &parsed
}
