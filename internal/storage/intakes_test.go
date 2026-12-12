package storage

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func intkDate(day int) domain.LocalDate {
	return domain.LocalDate{Year: 2026, Month: time.December, Day: day}
}

func intkClock(hour, minute int) domain.LocalTime {
	return domain.LocalTime{Hour: hour, Minute: minute}
}

func intkAt(day, hour int) time.Time {
	return time.Date(2026, time.December, day, hour, 0, 0, 0, time.UTC)
}

func intkEnsureFor(
	t *testing.T,
	s *Store,
	chatID, medID int64,
	date domain.LocalDate,
	clock domain.LocalTime,
	scheduledAt time.Time,
) domain.Intake {
	t.Helper()
	in, err := s.EnsureIntake(context.Background(), domain.Intake{
		ChatID:       chatID,
		MedicationID: medID,
		LocalDate:    date,
		Clock:        clock,
		Dose:         "1",
		ScheduledAt:  scheduledAt,
		Status:       domain.IntakePending,
		CreatedAt:    scheduledAt.Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("ensure intake %s %s: %v", date, clock, err)
	}

	return in
}

func intkEnsure(
	t *testing.T,
	s *Store,
	medID int64,
	date domain.LocalDate,
	clock domain.LocalTime,
	scheduledAt time.Time,
) domain.Intake {
	t.Helper()

	return intkEnsureFor(t, s, testChatID, medID, date, clock, scheduledAt)
}

func intkLoad(t *testing.T, s *Store, intakeID int64) domain.Intake {
	t.Helper()
	in, err := s.GetIntake(context.Background(), intakeID)
	if err != nil {
		t.Fatalf("get intake %d: %v", intakeID, err)
	}

	return in
}

func intkForceDecision(t *testing.T, s *Store, intakeID int64, status domain.IntakeStatus, missedAt *time.Time) {
	t.Helper()
	if missedAt == nil {
		execSeed(t, s, "UPDATE intakes SET status = ? WHERE id = ?", string(status), intakeID)

		return
	}
	execSeed(t, s, "UPDATE intakes SET status = ?, missed_at = ? WHERE id = ?",
		string(status), fmtTime(*missedAt), intakeID)
}

func intkSetCutoff(t *testing.T, s *Store, intakeID int64, at time.Time) {
	t.Helper()
	execSeed(t, s, "UPDATE intakes SET missed_cutoff_at = ? WHERE id = ?", fmtTime(at), intakeID)
}

func intkRename(t *testing.T, s *Store, medID int64, name string) {
	t.Helper()
	execSeed(t, s, "UPDATE medications SET name = ? WHERE id = ?", name, medID)
}

func intkSeedReminder(
	t *testing.T,
	s *Store,
	intakeID int64,
	kind domain.ReminderKind,
	status domain.ReminderStatus,
) {
	t.Helper()
	created := fmtTime(time.Now())
	execSeed(t, s,
		"INSERT INTO reminders (chat_id, intake_id, kind, lead_minutes, fire_at, status, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)",
		testChatID, intakeID, string(kind), testLead, created, string(status), created)
}

func intkSeedMessage(t *testing.T, s *Store, telegramID int) int64 {
	t.Helper()
	created := fmtTime(time.Now())
	result, err := s.db.ExecContext(context.Background(),
		"INSERT INTO reminder_messages (chat_id, telegram_message_id, kind, intake_clock, scheduled_at, "+
			"lead_minutes, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		testChatID, telegramID, string(domain.ReminderFinal), seedClockMorning, created, testLead, created)
	if err != nil {
		t.Fatalf("seed reminder message: %v", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("reminder message id: %v", err)
	}

	return id
}

func intkSeedItem(t *testing.T, s *Store, messageID, intakeID int64) {
	t.Helper()
	execSeed(t, s,
		"INSERT INTO reminder_message_items (message_id, intake_id, position, med_name, dose) "+
			"VALUES (?, ?, ?, ?, ?)",
		messageID, intakeID, 0, "Med", "1")
}

func intkReminderCount(t *testing.T, s *Store, intakeID int64, status domain.ReminderStatus) int {
	t.Helper()

	return countRows(t, s, "SELECT COUNT(*) FROM reminders WHERE intake_id = ? AND status = ?",
		intakeID, string(status))
}

func TestEnsureIntakeIdempotent(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	date := intkDate(12)
	clock := intkClock(9, 0)
	scheduled := intkAt(12, 9)
	in := domain.Intake{
		ChatID:       testChatID,
		MedicationID: medID,
		LocalDate:    date,
		Clock:        clock,
		Dose:         "1 таблетка",
		ScheduledAt:  scheduled,
		Status:       domain.IntakePending,
		CreatedAt:    scheduled.Add(-time.Hour),
	}

	first, err := store.EnsureIntake(context.Background(), in)
	if err != nil {
		t.Fatalf("first ensure: %v", err)
	}
	if first.ID == 0 {
		t.Fatal("first intake id is zero")
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes"); got != 1 {
		t.Fatalf("intakes after first ensure = %d, want 1", got)
	}

	second, err := store.EnsureIntake(context.Background(), in)
	if err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("second intake id = %d, want %d", second.ID, first.ID)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes"); got != 1 {
		t.Fatalf("intakes after second ensure = %d, want 1", got)
	}
	if !second.ScheduledAt.Equal(scheduled) || second.LocalDate != date || second.Clock != clock {
		t.Fatalf("stored intake = %+v, want date %s clock %s at %s", second, date, clock, scheduled)
	}
	if second.Dose != in.Dose || second.Status != domain.IntakePending {
		t.Fatalf("stored dose/status = %q/%q, want %q/%q", second.Dose, second.Status, in.Dose, in.Status)
	}

	other := in
	other.Clock = intkClock(21, 0)
	third, err := store.EnsureIntake(context.Background(), other)
	if err != nil {
		t.Fatalf("ensure other clock: %v", err)
	}
	if third.ID == first.ID {
		t.Fatalf("intake with another clock reused id %d", first.ID)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes"); got != 2 {
		t.Fatalf("intakes after another clock = %d, want 2", got)
	}
}

func TestCloseIntakeRecordsDecision(t *testing.T) {
	now := intkAt(12, 13)
	for _, tt := range []struct {
		name string
		to   domain.IntakeStatus
	}{
		{name: "taken", to: domain.IntakeTaken},
		{name: "skipped", to: domain.IntakeSkipped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			seedUser(t, store, testChatID)
			medID := seedMedication(t, store, testChatID, seedClockMorning)
			in := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))
			intkSeedReminder(t, store, in.ID, domain.ReminderRepeat, domain.ReminderScheduled)
			intkSeedReminder(t, store, in.ID, domain.ReminderFinal, domain.ReminderSent)

			closed, err := store.CloseIntake(context.Background(), testChatID, in.ID, tt.to, now)
			if err != nil {
				t.Fatalf("close intake: %v", err)
			}
			if closed.Status != tt.to {
				t.Fatalf("closed status = %q, want %q", closed.Status, tt.to)
			}
			if closed.ResolvedAt == nil || !closed.ResolvedAt.Equal(now) {
				t.Fatalf("resolved_at = %v, want %s", closed.ResolvedAt, now)
			}
			if closed.MissedAt != nil {
				t.Fatalf("missed_at = %v, want nil", closed.MissedAt)
			}
			if got := intkReminderCount(t, store, in.ID, domain.ReminderCancelled); got != 1 {
				t.Fatalf("cancelled reminders = %d, want 1", got)
			}
			if got := intkReminderCount(t, store, in.ID, domain.ReminderSent); got != 1 {
				t.Fatalf("sent reminders = %d, want 1", got)
			}

			stored := intkLoad(t, store, in.ID)
			if stored.Status != tt.to || stored.ResolvedAt == nil || !stored.ResolvedAt.Equal(now) {
				t.Fatalf("stored intake = %+v, want status %q resolved at %s", stored, tt.to, now)
			}
		})
	}
}

func TestCloseIntakeFromNotified(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	in := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))
	intkForceDecision(t, store, in.ID, domain.IntakeNotified, nil)
	now := intkAt(12, 9)

	closed, err := store.CloseIntake(context.Background(), testChatID, in.ID, domain.IntakeSkipped, now)
	if err != nil {
		t.Fatalf("close notified intake: %v", err)
	}
	if closed.Status != domain.IntakeSkipped {
		t.Fatalf("closed status = %q, want skipped", closed.Status)
	}
	if closed.ResolvedAt == nil || !closed.ResolvedAt.Equal(now) {
		t.Fatalf("resolved_at = %v, want %s", closed.ResolvedAt, now)
	}
}

func TestCloseIntakeLateConfirmation(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	in := intkEnsure(t, store, medID, intkDate(11), intkClock(9, 0), intkAt(11, 9))
	missedAt := intkAt(11, 22)
	intkForceDecision(t, store, in.ID, domain.IntakeMissed, &missedAt)
	now := intkAt(12, 8)

	closed, err := store.CloseIntake(context.Background(), testChatID, in.ID, domain.IntakeTaken, now)
	if err != nil {
		t.Fatalf("close missed intake: %v", err)
	}
	if closed.Status != domain.IntakeTaken {
		t.Fatalf("closed status = %q, want taken", closed.Status)
	}
	if !closed.TakenLate() {
		t.Fatal("late confirmation is not marked late")
	}
	if closed.MissedAt == nil || !closed.MissedAt.Equal(missedAt) {
		t.Fatalf("missed_at = %v, want %s", closed.MissedAt, missedAt)
	}
	if closed.ResolvedAt == nil || !closed.ResolvedAt.Equal(now) {
		t.Fatalf("resolved_at = %v, want %s", closed.ResolvedAt, now)
	}
}

func TestCloseIntakeRepeatsDecision(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	in := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))
	first := intkAt(12, 9)

	if _, err := store.CloseIntake(context.Background(), testChatID, in.ID, domain.IntakeTaken, first); err != nil {
		t.Fatalf("first close: %v", err)
	}
	second, err := store.CloseIntake(context.Background(), testChatID, in.ID, domain.IntakeTaken, intkAt(12, 10))
	if err != nil {
		t.Fatalf("second close: %v", err)
	}
	if second.ResolvedAt == nil || !second.ResolvedAt.Equal(first) {
		t.Fatalf("resolved_at after second close = %v, want %s", second.ResolvedAt, first)
	}
	stored := intkLoad(t, store, in.ID)
	if stored.ResolvedAt == nil || !stored.ResolvedAt.Equal(first) {
		t.Fatalf("stored resolved_at = %v, want %s", stored.ResolvedAt, first)
	}
}

func TestCloseIntakeRejectsInvalidTransitions(t *testing.T) {
	now := intkAt(12, 13)
	lateMissed := intkAt(12, 12)
	for _, tt := range []struct {
		name   string
		from   domain.IntakeStatus
		to     domain.IntakeStatus
		missed bool
	}{
		{name: "taken to skipped", from: domain.IntakeTaken, to: domain.IntakeSkipped, missed: false},
		{name: "missed to skipped", from: domain.IntakeMissed, to: domain.IntakeSkipped, missed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(t)
			seedUser(t, store, testChatID)
			medID := seedMedication(t, store, testChatID, seedClockMorning)
			in := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))
			var missedAt *time.Time
			if tt.missed {
				missedAt = &lateMissed
			}
			intkForceDecision(t, store, in.ID, tt.from, missedAt)

			_, err := store.CloseIntake(context.Background(), testChatID, in.ID, tt.to, now)
			if !errors.Is(err, domain.ErrInvalidTransition) {
				t.Fatalf("close error = %v, want %v", err, domain.ErrInvalidTransition)
			}
			if stored := intkLoad(t, store, in.ID); stored.Status != tt.from {
				t.Fatalf("stored status = %q, want %q", stored.Status, tt.from)
			}
		})
	}

	t.Run("invalid target", func(t *testing.T) {
		store := newTestStore(t)
		seedUser(t, store, testChatID)
		medID := seedMedication(t, store, testChatID, seedClockMorning)
		in := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))

		_, err := store.CloseIntake(context.Background(), testChatID, in.ID, domain.IntakeMissed, now)
		if !errors.Is(err, domain.ErrInvalidTransition) {
			t.Fatalf("close error = %v, want %v", err, domain.ErrInvalidTransition)
		}
		if stored := intkLoad(t, store, in.ID); stored.Status != domain.IntakePending {
			t.Fatalf("stored status = %q, want pending", stored.Status)
		}
	})
}

func TestCloseIntakeRejectsForeignChat(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	seedUser(t, store, otherChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	in := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))

	_, err := store.CloseIntake(context.Background(), otherChatID, in.ID, domain.IntakeTaken, intkAt(12, 13))
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("close error = %v, want %v", err, domain.ErrForbidden)
	}
	if stored := intkLoad(t, store, in.ID); stored.Status != domain.IntakePending {
		t.Fatalf("stored status = %q, want pending", stored.Status)
	}
}

func TestCloseIntakeUnknown(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)

	_, err := store.CloseIntake(context.Background(), testChatID, 999999, domain.IntakeTaken, intkAt(12, 13))
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("close error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestMarkOverdueIntakesMissed(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	now := intkAt(12, 12)

	withCutoff := intkEnsure(t, store, medID, intkDate(12), intkClock(9, 0), intkAt(12, 9))
	intkForceDecision(t, store, withCutoff.ID, domain.IntakeNotified, nil)
	intkSetCutoff(t, store, withCutoff.ID, intkAt(12, 11))

	overdue := intkEnsure(t, store, medID, intkDate(11), intkClock(22, 0), intkAt(11, 23))
	recent := intkEnsure(t, store, medID, intkDate(12), intkClock(11, 0), intkAt(12, 11))
	closed := intkEnsure(t, store, medID, intkDate(11), intkClock(20, 0), intkAt(11, 20))
	intkForceDecision(t, store, closed.ID, domain.IntakeTaken, nil)

	intkSeedReminder(t, store, withCutoff.ID, domain.ReminderRepeat, domain.ReminderScheduled)
	intkSeedReminder(t, store, overdue.ID, domain.ReminderRepeat, domain.ReminderScheduled)
	intkSeedReminder(t, store, overdue.ID, domain.ReminderFinal, domain.ReminderSent)

	moved, err := store.MarkOverdueIntakesMissed(context.Background(), now)
	if err != nil {
		t.Fatalf("mark overdue intakes missed: %v", err)
	}
	if moved != 2 {
		t.Fatalf("moved intakes = %d, want 2", moved)
	}
	for _, id := range []int64{withCutoff.ID, overdue.ID} {
		stored := intkLoad(t, store, id)
		if stored.Status != domain.IntakeMissed {
			t.Fatalf("intake %d status = %q, want missed", id, stored.Status)
		}
		if stored.MissedAt == nil || !stored.MissedAt.Equal(now) {
			t.Fatalf("intake %d missed_at = %v, want %s", id, stored.MissedAt, now)
		}
	}
	if stored := intkLoad(t, store, recent.ID); stored.Status != domain.IntakePending {
		t.Fatalf("recent intake status = %q, want pending", stored.Status)
	}
	if stored := intkLoad(t, store, closed.ID); stored.Status != domain.IntakeTaken {
		t.Fatalf("closed intake status = %q, want taken", stored.Status)
	}
	if got := intkReminderCount(t, store, withCutoff.ID, domain.ReminderCancelled); got != 1 {
		t.Fatalf("cancelled reminders of cutoff intake = %d, want 1", got)
	}
	if got := intkReminderCount(t, store, overdue.ID, domain.ReminderCancelled); got != 1 {
		t.Fatalf("cancelled reminders of overdue intake = %d, want 1", got)
	}
	if got := intkReminderCount(t, store, overdue.ID, domain.ReminderSent); got != 1 {
		t.Fatalf("sent reminders of overdue intake = %d, want 1", got)
	}
}

func TestResetFutureScheduleByMedication(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	now := intkAt(12, 12)

	futurePending := intkEnsure(t, store, medID, intkDate(13), intkClock(9, 0), intkAt(13, 9))
	futureNotified := intkEnsure(t, store, medID, intkDate(13), intkClock(10, 0), intkAt(13, 10))
	intkForceDecision(t, store, futureNotified.ID, domain.IntakeNotified, nil)
	pastNotified := intkEnsure(t, store, medID, intkDate(11), intkClock(9, 0), intkAt(11, 9))
	intkForceDecision(t, store, pastNotified.ID, domain.IntakeNotified, nil)
	futureTaken := intkEnsure(t, store, medID, intkDate(13), intkClock(11, 0), intkAt(13, 11))
	intkForceDecision(t, store, futureTaken.ID, domain.IntakeTaken, nil)

	sentMessage := intkSeedMessage(t, store, 501)
	intkSeedItem(t, store, sentMessage, futurePending.ID)
	intkSeedItem(t, store, sentMessage, pastNotified.ID)
	unsentMessage := intkSeedMessage(t, store, 0)
	intkSeedItem(t, store, unsentMessage, futureNotified.ID)
	keptMessage := intkSeedMessage(t, store, 502)
	intkSeedItem(t, store, keptMessage, pastNotified.ID)

	intkSeedReminder(t, store, futurePending.ID, domain.ReminderFinal, domain.ReminderScheduled)
	intkSeedReminder(t, store, futureNotified.ID, domain.ReminderFinal, domain.ReminderScheduled)

	messages, err := store.ResetFutureScheduleByMedication(context.Background(), testChatID, medID, now)
	if err != nil {
		t.Fatalf("reset future schedule: %v", err)
	}
	if !slices.Equal(messages, []int64{sentMessage}) {
		t.Fatalf("redrawn messages = %v, want [%d]", messages, sentMessage)
	}
	for _, id := range []int64{futurePending.ID, futureNotified.ID} {
		if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", id); got != 0 {
			t.Fatalf("future intake %d survived the reset", id)
		}
		if got := countRows(t, store, "SELECT COUNT(*) FROM reminders WHERE intake_id = ?", id); got != 0 {
			t.Fatalf("reminders of future intake %d survived the reset", id)
		}
		if got := countRows(t, store,
			"SELECT COUNT(*) FROM reminder_message_items WHERE intake_id = ?", id); got != 0 {
			t.Fatalf("message items of future intake %d survived the reset", id)
		}
	}
	for _, id := range []int64{pastNotified.ID, futureTaken.ID} {
		if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", id); got != 1 {
			t.Fatalf("kept intake %d is missing", id)
		}
	}
	if got := countRows(t, store,
		"SELECT COUNT(*) FROM reminder_message_items WHERE intake_id = ?", pastNotified.ID); got != 2 {
		t.Fatalf("kept message items = %d, want 2", got)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM reminder_messages WHERE id = ?", sentMessage); got != 1 {
		t.Fatalf("sent message row was deleted")
	}
}

func TestResetFutureScheduleByMedicationStaysInTheChat(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	now := intkAt(12, 12)
	future := intkEnsure(t, store, medID, intkDate(13), intkClock(9, 0), intkAt(13, 9))

	messages, err := store.ResetFutureScheduleByMedication(context.Background(), otherChatID, medID, now)
	if err != nil {
		t.Fatalf("reset the schedule of another chat: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("messages to redraw for another chat = %v, want none", messages)
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", future.ID); got != 1 {
		t.Fatalf("intakes of another chat = %d, want 1", got)
	}
}

func TestResetFutureScheduleByUser(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	seedUser(t, store, otherChatID)
	firstMed := seedMedication(t, store, testChatID, seedClockMorning)
	secondMed := seedMedication(t, store, testChatID, seedClockEvening)
	foreignMed := seedMedication(t, store, otherChatID, seedClockMorning)
	now := intkAt(12, 12)

	firstFuture := intkEnsure(t, store, firstMed, intkDate(13), intkClock(9, 0), intkAt(13, 9))
	secondFuture := intkEnsure(t, store, secondMed, intkDate(13), intkClock(9, 30), intkAt(13, 9))
	intkForceDecision(t, store, secondFuture.ID, domain.IntakeNotified, nil)
	keptPast := intkEnsure(t, store, firstMed, intkDate(11), intkClock(9, 0), intkAt(11, 9))
	intkForceDecision(t, store, keptPast.ID, domain.IntakeNotified, nil)
	foreignFuture := intkEnsureFor(t, store, otherChatID, foreignMed,
		intkDate(13), intkClock(9, 0), intkAt(13, 9))

	message := intkSeedMessage(t, store, 601)
	intkSeedItem(t, store, message, firstFuture.ID)
	intkSeedItem(t, store, message, secondFuture.ID)

	messages, err := store.ResetFutureScheduleByUser(context.Background(), testChatID, now)
	if err != nil {
		t.Fatalf("reset future schedule of user: %v", err)
	}
	if !slices.Equal(messages, []int64{message}) {
		t.Fatalf("redrawn messages = %v, want [%d]", messages, message)
	}
	for _, id := range []int64{firstFuture.ID, secondFuture.ID} {
		if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", id); got != 0 {
			t.Fatalf("future intake %d of the user survived the reset", id)
		}
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", keptPast.ID); got != 1 {
		t.Fatal("past intake of the user was deleted")
	}
	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", foreignFuture.ID); got != 1 {
		t.Fatal("future intake of another chat was deleted")
	}
}

func TestHasOpenOrFutureIntakes(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	now := intkAt(12, 12)

	emptyMed := seedMedication(t, store, testChatID)
	openPastMed := seedMedication(t, store, testChatID)
	intkEnsure(t, store, openPastMed, intkDate(11), intkClock(9, 0), intkAt(11, 9))
	closedPastMed := seedMedication(t, store, testChatID)
	closedPast := intkEnsure(
		t,
		store,
		closedPastMed,
		intkDate(11),
		intkClock(9, 0),
		intkAt(11, 9),
	)
	intkForceDecision(t, store, closedPast.ID, domain.IntakeTaken, nil)
	openFutureMed := seedMedication(t, store, testChatID)
	intkEnsure(t, store, openFutureMed, intkDate(13), intkClock(9, 0), intkAt(13, 9))
	closedFutureMed := seedMedication(t, store, testChatID)
	closedFuture := intkEnsure(t, store, closedFutureMed,
		intkDate(13), intkClock(9, 0), intkAt(13, 9))
	intkForceDecision(t, store, closedFuture.ID, domain.IntakeTaken, nil)

	for _, tt := range []struct {
		name string
		med  int64
		want bool
	}{
		{name: "no intakes", med: emptyMed, want: false},
		{name: "open past", med: openPastMed, want: true},
		{name: "closed past", med: closedPastMed, want: false},
		{name: "open future", med: openFutureMed, want: true},
		{name: "closed future", med: closedFutureMed, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.HasOpenOrFutureIntakes(context.Background(), tt.med, now)
			if err != nil {
				t.Fatalf("has open or future intakes: %v", err)
			}
			if got != tt.want {
				t.Fatalf("has open or future intakes = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestHistoryAndAdherence(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	seedUser(t, store, otherChatID)
	aspirin := seedMedication(t, store, testChatID, seedClockMorning)
	intkRename(t, store, aspirin, "Aspirin")
	magnesium := seedMedication(t, store, testChatID, seedClockEvening)
	intkRename(t, store, magnesium, "Magnesium")

	onTime := intkEnsure(t, store, aspirin, intkDate(10), intkClock(9, 0), intkAt(10, 9))
	intkForceDecision(t, store, onTime.ID, domain.IntakeTaken, nil)
	lateAt := intkAt(11, 12)
	late := intkEnsure(t, store, aspirin, intkDate(11), intkClock(9, 0), intkAt(11, 9))
	intkForceDecision(t, store, late.ID, domain.IntakeTaken, &lateAt)
	missedAt := intkAt(12, 22)
	missed := intkEnsure(t, store, aspirin, intkDate(12), intkClock(9, 0), intkAt(12, 9))
	intkForceDecision(t, store, missed.ID, domain.IntakeMissed, &missedAt)
	skipped := intkEnsure(t, store, magnesium, intkDate(10), intkClock(21, 0), intkAt(10, 21))
	intkForceDecision(t, store, skipped.ID, domain.IntakeSkipped, nil)
	missedSecond := intkEnsure(
		t,
		store,
		magnesium,
		intkDate(11),
		intkClock(21, 0),
		intkAt(11, 21),
	)
	intkForceDecision(t, store, missedSecond.ID, domain.IntakeMissed, &missedAt)
	intkEnsure(t, store, magnesium, intkDate(12), intkClock(21, 0), intkAt(12, 21))
	beforeRange := intkEnsure(t, store, aspirin, intkDate(9), intkClock(9, 0), intkAt(9, 9))
	intkForceDecision(t, store, beforeRange.ID, domain.IntakeTaken, nil)
	afterRange := intkEnsure(t, store, aspirin, intkDate(13), intkClock(9, 0), intkAt(13, 9))
	intkForceDecision(t, store, afterRange.ID, domain.IntakeTaken, nil)

	history, err := store.History(context.Background(), testChatID, intkDate(10), intkDate(12))
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	wantHistory := []domain.DayHistoryEntry{
		{LocalDate: intkDate(12), Clock: intkClock(9, 0), MedName: "Aspirin", Dose: "1", Status: domain.IntakeMissed},
		{
			LocalDate: intkDate(11),
			Clock:     intkClock(9, 0),
			MedName:   "Aspirin",
			Dose:      "1",
			Status:    domain.IntakeTaken,
			TakenLate: true,
		},
		{
			LocalDate: intkDate(11),
			Clock:     intkClock(21, 0),
			MedName:   "Magnesium",
			Dose:      "1",
			Status:    domain.IntakeMissed,
		},
		{LocalDate: intkDate(10), Clock: intkClock(9, 0), MedName: "Aspirin", Dose: "1", Status: domain.IntakeTaken},
		{
			LocalDate: intkDate(10),
			Clock:     intkClock(21, 0),
			MedName:   "Magnesium",
			Dose:      "1",
			Status:    domain.IntakeSkipped,
		},
	}
	if !slices.Equal(history, wantHistory) {
		t.Fatalf("history = %+v, want %+v", history, wantHistory)
	}

	adherence, err := store.Adherence(context.Background(), testChatID, intkDate(10), intkDate(12))
	if err != nil {
		t.Fatalf("adherence: %v", err)
	}
	wantAdherence := []domain.AdherenceStat{
		{MedicationID: aspirin, MedName: "Aspirin", Taken: 2, Due: 3},
		{MedicationID: magnesium, MedName: "Magnesium", Taken: 0, Due: 2},
	}
	if !slices.Equal(adherence, wantAdherence) {
		t.Fatalf("adherence = %+v, want %+v", adherence, wantAdherence)
	}

	emptyHistory, err := store.History(context.Background(), otherChatID, intkDate(10), intkDate(12))
	if err != nil {
		t.Fatalf("empty history: %v", err)
	}
	if len(emptyHistory) != 0 {
		t.Fatalf("history of a chat without intakes = %+v, want empty", emptyHistory)
	}
	emptyAdherence, err := store.Adherence(context.Background(), otherChatID, intkDate(10), intkDate(12))
	if err != nil {
		t.Fatalf("empty adherence: %v", err)
	}
	if len(emptyAdherence) != 0 {
		t.Fatalf("adherence of a chat without intakes = %+v, want empty", emptyAdherence)
	}
}
