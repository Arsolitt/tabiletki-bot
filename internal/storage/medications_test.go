package storage

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestCreateMedicationStoresTimesAndLeads(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	med := medTestMedication(testChatID, "Aspirin",
		medClock(t, seedClockMorning), medClock(t, seedClockEvening))
	med.Status = domain.MedStatusPaused

	created, err := store.CreateMedication(ctx, med, now)
	if err != nil {
		t.Fatalf("create medication: %v", err)
	}

	if created.Status != domain.MedStatusActive {
		t.Fatalf("status = %q, want %q", created.Status, domain.MedStatusActive)
	}

	if created.ID == 0 || created.ChatID != testChatID {
		t.Fatalf("created medication ids = %d / %d", created.ID, created.ChatID)
	}

	wantLeads := []int{1440, 60, 15}
	if !slices.Equal(created.CustomLeads, wantLeads) {
		t.Fatalf("custom leads = %v, want %v", created.CustomLeads, wantLeads)
	}

	if len(created.Times) != 2 {
		t.Fatalf("times = %d, want 2", len(created.Times))
	}

	for position, slot := range created.Times {
		if slot.ID == 0 {
			t.Fatalf("time %d has no id", position)
		}

		if slot.Position != position {
			t.Fatalf("time %d position = %d", position, slot.Position)
		}
	}

	if !created.CreatedAt.Equal(now) || !created.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps = %v / %v, want %v", created.CreatedAt, created.UpdatedAt, now)
	}

	stored, err := store.GetMedication(ctx, testChatID, created.ID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.Status != domain.MedStatusActive || stored.Name != "Aspirin" {
		t.Fatalf("stored medication = %v", stored)
	}

	if !slices.Equal(stored.CustomLeads, wantLeads) {
		t.Fatalf("stored custom leads = %v, want %v", stored.CustomLeads, wantLeads)
	}

	if len(stored.Times) != 2 || stored.Times[0].Clock != medClock(t, seedClockMorning) ||
		stored.Times[1].Clock != medClock(t, seedClockEvening) {
		t.Fatalf("stored times = %v", stored.Times)
	}
}

func TestCreateMedicationEnforcesLimit(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	for range domain.MaxMedicationsPerUser {
		med := medTestMedication(testChatID, "Limit test", medClock(t, seedClockMorning))

		if _, err := store.CreateMedication(ctx, med, now); err != nil {
			t.Fatalf("create medication under limit: %v", err)
		}
	}

	extra := medTestMedication(testChatID, "Overflow", medClock(t, seedClockMorning))

	if _, err := store.CreateMedication(ctx, extra, now); !errors.Is(err, domain.ErrLimitReached) {
		t.Fatalf("over limit error = %v, want %v", err, domain.ErrLimitReached)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM medications"); rows != domain.MaxMedicationsPerUser {
		t.Fatalf("medications = %d, want %d", rows, domain.MaxMedicationsPerUser)
	}
}

func TestUpdateMedicationReplacesTimesAndKeepsStatus(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()
	created := medTestCreated(t, store, testChatID, "Aspirin",
		medClock(t, seedClockMorning), medClock(t, seedClockEvening))

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusPaused, now,
	); err != nil {
		t.Fatalf("pause medication: %v", err)
	}

	update := medTestMedication(testChatID, "Aspirin Forte", medClock(t, "12:30"))
	update.ID = created.ID

	updated, err := store.UpdateMedication(ctx, update, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("update medication: %v", err)
	}

	if updated.Status != domain.MedStatusPaused {
		t.Fatalf("status = %q, want %q", updated.Status, domain.MedStatusPaused)
	}

	if !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("created_at = %v, want %v", updated.CreatedAt, created.CreatedAt)
	}

	if updated.Name != "Aspirin Forte" || len(updated.Times) != 1 ||
		updated.Times[0].Clock != medClock(t, "12:30") {
		t.Fatalf("updated medication = %v", updated)
	}

	stored, err := store.GetMedication(ctx, testChatID, created.ID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.Status != domain.MedStatusPaused || stored.Name != "Aspirin Forte" {
		t.Fatalf("stored medication = %v", stored)
	}

	if len(stored.Times) != 1 || stored.Times[0].Clock != medClock(t, "12:30") {
		t.Fatalf("stored times = %v", stored.Times)
	}

	missing := update
	missing.ID = created.ID + 1

	if _, err := store.UpdateMedication(ctx, missing, now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown medication error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestGetMedicationScopesToChat(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	created := medTestCreated(t, store, testChatID, "Aspirin", medClock(t, seedClockMorning))

	if _, err := store.TouchUser(ctx, otherChatID, medTestNow()); err != nil {
		t.Fatalf("touch other user: %v", err)
	}

	if _, err := store.GetMedication(ctx, otherChatID, created.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign medication error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestListMedicationsFiltersAndLoadsTimes(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()

	alpha := medTestCreated(t, store, testChatID, "Alpha",
		medClock(t, seedClockMorning), medClock(t, seedClockEvening))
	beta := medTestCreated(t, store, testChatID, "Beta", medClock(t, seedClockMorning))
	gamma := medTestCreated(t, store, testChatID, "Gamma", medClock(t, seedClockEvening))
	omega := medTestCreated(t, store, otherChatID, "Omega", medClock(t, seedClockMorning))

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, beta.ID, domain.MedStatusCancelled, now,
	); err != nil {
		t.Fatalf("cancel medication: %v", err)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, gamma.ID, domain.MedStatusFinished, now,
	); err != nil {
		t.Fatalf("finish medication: %v", err)
	}

	all, err := store.ListMedications(ctx, testChatID)
	if err != nil {
		t.Fatalf("list medications: %v", err)
	}

	if len(all) != 3 {
		t.Fatalf("medications = %d, want 3", len(all))
	}

	names := []string{all[0].Name, all[1].Name, all[2].Name}
	if !slices.Equal(names, []string{"Alpha", "Beta", "Gamma"}) {
		t.Fatalf("names = %v", names)
	}

	medTestRequireTimes(t, all[0].Times, 2)
	medTestRequireTimes(t, all[1].Times, 1)
	medTestRequireTimes(t, all[2].Times, 1)

	active, err := store.ListMedications(ctx, testChatID, domain.MedStatusActive)
	if err != nil {
		t.Fatalf("list active medications: %v", err)
	}

	if len(active) != 1 || active[0].ID != alpha.ID {
		t.Fatalf("active medications = %v", active)
	}

	archive, err := store.ListMedications(
		ctx, testChatID, domain.MedStatusCancelled, domain.MedStatusFinished)
	if err != nil {
		t.Fatalf("list archived medications: %v", err)
	}

	if len(archive) != 2 || archive[0].ID != beta.ID || archive[1].ID != gamma.ID {
		t.Fatalf("archived medications = %v", archive)
	}

	everywhere, err := store.ListAllMedications(ctx)
	if err != nil {
		t.Fatalf("list all medications: %v", err)
	}

	ids := []int64{everywhere[0].ID, everywhere[1].ID, everywhere[2].ID, everywhere[3].ID}
	if !slices.Equal(ids, []int64{alpha.ID, beta.ID, gamma.ID, omega.ID}) {
		t.Fatalf("all medication ids = %v", ids)
	}

	activeEverywhere, err := store.ListAllMedications(ctx, domain.MedStatusActive)
	if err != nil {
		t.Fatalf("list all active medications: %v", err)
	}

	if len(activeEverywhere) != 2 {
		t.Fatalf("active medications everywhere = %d, want 2", len(activeEverywhere))
	}
}

func TestCountMedicationsPerChat(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	medTestCreated(t, store, testChatID, "Alpha", medClock(t, seedClockMorning))
	medTestCreated(t, store, testChatID, "Beta", medClock(t, seedClockMorning))
	medTestCreated(t, store, otherChatID, "Omega", medClock(t, seedClockMorning))

	count, err := store.CountMedications(ctx, testChatID)
	if err != nil {
		t.Fatalf("count medications: %v", err)
	}

	if count != 2 {
		t.Fatalf("medications of first chat = %d, want 2", count)
	}

	count, err = store.CountMedications(ctx, otherChatID)
	if err != nil {
		t.Fatalf("count medications: %v", err)
	}

	if count != 1 {
		t.Fatalf("medications of other chat = %d, want 1", count)
	}
}

func TestTransitionMedicationStatusStopsReminders(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()
	created := medTestCreated(t, store, testChatID, "Aspirin", medClock(t, seedClockMorning))

	future := now.Add(time.Hour)
	openFuture := medSeedIntake(t, store, created.ID, "09:00", future, domain.IntakePending)
	medSeedIntake(t, store, created.ID, "10:00", future, domain.IntakeNotified)
	pastIntake := medSeedIntake(t, store, created.ID, "08:00", now.Add(-time.Hour),
		domain.IntakePending)
	takenFuture := medSeedIntake(t, store, created.ID, "11:00", future,
		domain.IntakeTaken)

	keptReminder := medSeedReminder(t, store, pastIntake,
		domain.ReminderFinal, domain.ReminderScheduled, 0)
	sentReminder := medSeedReminder(t, store, pastIntake,
		domain.ReminderEarly, domain.ReminderSent, 15)
	medSeedReminder(t, store, openFuture, domain.ReminderEarly, domain.ReminderScheduled, 15)

	paused, err := store.TransitionMedicationStatus(ctx, testChatID, created.ID, domain.MedStatusPaused, now)
	if err != nil {
		t.Fatalf("pause medication: %v", err)
	}

	if paused.Status != domain.MedStatusPaused {
		t.Fatalf("status = %q, want %q", paused.Status, domain.MedStatusPaused)
	}

	if status := medReminderStatus(t, store, keptReminder); status != string(domain.ReminderCancelled) {
		t.Fatalf("kept reminder status = %q, want %q", status, domain.ReminderCancelled)
	}

	if status := medReminderStatus(t, store, sentReminder); status != string(domain.ReminderSent) {
		t.Fatalf("sent reminder status = %q, want %q", status, domain.ReminderSent)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM reminders WHERE intake_id = ?", openFuture); rows != 0 {
		t.Fatalf("reminders of deleted intake = %d, want 0", rows)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", openFuture); rows != 0 {
		t.Fatalf("future open intake survived the pause")
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", pastIntake); rows != 1 {
		t.Fatalf("past intake was deleted")
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", takenFuture); rows != 1 {
		t.Fatalf("taken intake was deleted")
	}
}

func TestTransitionMedicationStatusTransitions(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()
	created := medTestCreated(t, store, testChatID, "Aspirin", medClock(t, seedClockMorning))

	paused, err := store.TransitionMedicationStatus(ctx, testChatID, created.ID, domain.MedStatusPaused, now)
	if err != nil {
		t.Fatalf("pause medication: %v", err)
	}

	later := now.Add(time.Hour)
	stillOpen := medSeedIntake(t, store, created.ID, "12:00", later, domain.IntakePending)
	stillScheduled := medSeedReminder(t, store, stillOpen,
		domain.ReminderFinal, domain.ReminderScheduled, 0)

	resumed, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusActive, later)
	if err != nil {
		t.Fatalf("resume paused medication: %v", err)
	}

	if resumed.Status != domain.MedStatusActive || !resumed.UpdatedAt.Equal(later) {
		t.Fatalf("resumed medication = %v", resumed)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", stillOpen); rows != 1 {
		t.Fatalf("paused -> active removed an intake")
	}

	if status := medReminderStatus(t, store, stillScheduled); status != string(domain.ReminderScheduled) {
		t.Fatalf("paused -> active changed reminder status to %q", status)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusCancelled, later,
	); err != nil {
		t.Fatalf("cancel medication: %v", err)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusActive, later,
	); err != nil {
		t.Fatalf("resume cancelled medication: %v", err)
	}

	before, err := store.GetMedication(ctx, testChatID, created.ID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	same, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusActive, later.Add(time.Hour))
	if err != nil {
		t.Fatalf("same status transition: %v", err)
	}

	if same.Status != domain.MedStatusActive || !same.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("same status changed the row: %v", same)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedicationStatus("taken"), later,
	); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("invalid target error = %v, want %v", err, domain.ErrInvalidTransition)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, otherChatID, paused.ID, domain.MedStatusPaused, later,
	); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign medication error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestTransitionMedicationStatusRejectsStaleRow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bot.db")
	store := openAt(t, path)
	ctx := context.Background()
	now := medTestNow()
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)

	lock := staleWriteTx(t, path,
		"UPDATE medications SET status = ? WHERE id = ?",
		string(domain.MedStatusCancelled), medID)

	done := make(chan struct{})
	var gotErr error

	go func() {
		defer close(done)
		_, gotErr = store.TransitionMedicationStatus(ctx, testChatID, medID, domain.MedStatusPaused, now)
	}()

	time.Sleep(staleWriteHold)

	if err := lock.Commit(); err != nil {
		t.Fatalf("commit concurrent status: %v", err)
	}

	<-done

	if gotErr == nil {
		t.Fatal("transition on a stale row succeeded")
	}

	stored, err := store.GetMedication(ctx, testChatID, medID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.Status != domain.MedStatusCancelled {
		t.Fatalf("status = %q, want %q", stored.Status, domain.MedStatusCancelled)
	}
}

func TestResumeMedicationRejectsStaleRow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bot.db")
	store := openAt(t, path)
	ctx := context.Background()
	now := medTestNow()
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)

	execSeed(t, store, "UPDATE medications SET status = ?, end_date = ? WHERE id = ?",
		string(domain.MedStatusFinished), "2026-12-10", medID)

	lock := staleWriteTx(t, path,
		"UPDATE medications SET status = ?, end_date = ? WHERE id = ?",
		string(domain.MedStatusActive), "2027-01-05", medID)

	resumeEnd := domain.LocalDate{Year: 2026, Month: 12, Day: 15}

	done := make(chan struct{})
	var gotErr error

	go func() {
		defer close(done)
		_, gotErr = store.ResumeMedication(ctx, testChatID, medID, &resumeEnd, now)
	}()

	time.Sleep(staleWriteHold)

	if err := lock.Commit(); err != nil {
		t.Fatalf("commit concurrent resume: %v", err)
	}

	<-done

	if gotErr == nil {
		t.Fatal("resume on a stale row succeeded")
	}

	stored, err := store.GetMedication(ctx, testChatID, medID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.Status != domain.MedStatusActive {
		t.Fatalf("status = %q, want %q", stored.Status, domain.MedStatusActive)
	}

	want := domain.LocalDate{Year: 2027, Month: 1, Day: 5}
	if stored.EndDate == nil || *stored.EndDate != want {
		t.Fatalf("end date = %v, want %v", stored.EndDate, want)
	}
}

func TestResumeMedicationRejectsPausedMedication(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()
	endDate := domain.LocalDate{Year: 2026, Month: 12, Day: 31}

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	med := medTestMedication(testChatID, "Aspirin", medClock(t, seedClockMorning))
	med.EndDate = &endDate

	created, err := store.CreateMedication(ctx, med, now)
	if err != nil {
		t.Fatalf("create medication: %v", err)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusPaused, now,
	); err != nil {
		t.Fatalf("pause medication: %v", err)
	}

	moved := domain.LocalDate{Year: 2027, Month: 1, Day: 15}

	if _, err := store.ResumeMedication(ctx, testChatID, created.ID, &moved, now.Add(time.Hour)); !errors.Is(
		err, domain.ErrInvalidTransition,
	) {
		t.Fatalf("resume paused error = %v, want %v", err, domain.ErrInvalidTransition)
	}

	stored, err := store.GetMedication(ctx, testChatID, created.ID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.Status != domain.MedStatusPaused {
		t.Fatalf("status = %q, want %q", stored.Status, domain.MedStatusPaused)
	}

	if stored.EndDate == nil || *stored.EndDate != endDate {
		t.Fatalf("end date = %v, want %v", stored.EndDate, endDate)
	}
}

func TestResumeMedication(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()
	endDate := domain.LocalDate{Year: 2026, Month: 12, Day: 31}

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	med := medTestMedication(testChatID, "Aspirin", medClock(t, seedClockMorning))
	med.EndDate = &endDate

	created, err := store.CreateMedication(ctx, med, now)
	if err != nil {
		t.Fatalf("create medication: %v", err)
	}

	if _, err := store.ResumeMedication(ctx, testChatID, created.ID, nil, now); !errors.Is(
		err, domain.ErrInvalidTransition,
	) {
		t.Fatalf("resume active error = %v, want %v", err, domain.ErrInvalidTransition)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusFinished, now,
	); err != nil {
		t.Fatalf("finish medication: %v", err)
	}

	resumed, err := store.ResumeMedication(ctx, testChatID, created.ID, nil, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("resume finished medication: %v", err)
	}

	if resumed.Status != domain.MedStatusActive || resumed.EndDate != nil {
		t.Fatalf("resumed medication = %v", resumed)
	}

	stored, err := store.GetMedication(ctx, testChatID, created.ID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.EndDate != nil {
		t.Fatalf("stored end date = %v, want nil", stored.EndDate)
	}

	if _, err := store.TransitionMedicationStatus(
		ctx, testChatID, created.ID, domain.MedStatusFinished, now,
	); err != nil {
		t.Fatalf("finish medication again: %v", err)
	}

	resumed, err = store.ResumeMedication(ctx, testChatID, created.ID, &endDate, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("resume with end date: %v", err)
	}

	if resumed.EndDate == nil || *resumed.EndDate != endDate {
		t.Fatalf("resumed end date = %v, want %v", resumed.EndDate, endDate)
	}

	stored, err = store.GetMedication(ctx, testChatID, created.ID)
	if err != nil {
		t.Fatalf("get medication: %v", err)
	}

	if stored.EndDate == nil || *stored.EndDate != endDate {
		t.Fatalf("stored end date = %v, want %v", stored.EndDate, endDate)
	}
}

func medTestNow() time.Time {
	return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
}

func medClock(t *testing.T, value string) domain.LocalTime {
	t.Helper()

	clock, err := domain.ParseClock(value)
	if err != nil {
		t.Fatalf("parse clock %q: %v", value, err)
	}

	return clock
}

func medTestMedication(chatID int64, name string, clocks ...domain.LocalTime) domain.Medication {
	times := make([]domain.MedicationTime, 0, len(clocks))

	for position, clock := range clocks {
		times = append(times, domain.MedicationTime{
			Position: position,
			Clock:    clock,
			Dose:     "1 tablet",
		})
	}

	return domain.Medication{
		Name:        name,
		Note:        "after food",
		DayPattern:  domain.DayPatternEveryDay,
		Times:       times,
		CustomLeads: []int{60, 1440, 15},
		ChatID:      chatID,
	}
}

func medTestCreated(t *testing.T, s *Store, chatID int64, name string, clocks ...domain.LocalTime) domain.Medication {
	t.Helper()

	now := medTestNow()

	if _, err := s.TouchUser(context.Background(), chatID, now); err != nil {
		t.Fatalf("touch user %d: %v", chatID, err)
	}

	created, err := s.CreateMedication(context.Background(),
		medTestMedication(chatID, name, clocks...), now)
	if err != nil {
		t.Fatalf("create medication %q: %v", name, err)
	}

	return created
}

func medTestRequireTimes(t *testing.T, times []domain.MedicationTime, want int) {
	t.Helper()

	if len(times) != want {
		t.Fatalf("times = %d, want %d", len(times), want)
	}

	for position, slot := range times {
		if slot.Position != position || slot.ID == 0 {
			t.Fatalf("time %d = %v", position, slot)
		}
	}
}

func medSeedIntake(
	t *testing.T, s *Store, medID int64, clock string, scheduledAt time.Time,
	status domain.IntakeStatus,
) int64 {
	t.Helper()

	result, err := s.db.ExecContext(context.Background(),
		"INSERT INTO intakes (chat_id, medication_id, local_date, clock, dose, scheduled_at, status, created_at) "+
			"VALUES (?, ?, ?, ?, '', ?, ?, ?)",
		testChatID, medID, seedDate, clock, fmtTime(scheduledAt), string(status), fmtTime(medTestNow()))
	if err != nil {
		t.Fatalf("seed intake %s: %v", clock, err)
	}

	intakeID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("seed intake id: %v", err)
	}

	return intakeID
}

func medSeedReminder(
	t *testing.T, s *Store, intakeID int64, kind domain.ReminderKind,
	status domain.ReminderStatus, lead int,
) int64 {
	t.Helper()

	stamp := fmtTime(medTestNow())

	result, err := s.db.ExecContext(context.Background(),
		"INSERT INTO reminders (chat_id, intake_id, kind, lead_minutes, repeat_index, fire_at, status, "+
			"created_at) VALUES (?, ?, ?, ?, 0, ?, ?, ?)",
		testChatID, intakeID, string(kind), lead, stamp, string(status), stamp)
	if err != nil {
		t.Fatalf("seed reminder: %v", err)
	}

	reminderID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("seed reminder id: %v", err)
	}

	return reminderID
}

func medReminderStatus(t *testing.T, s *Store, reminderID int64) string {
	t.Helper()

	var status string

	row := s.db.QueryRowContext(context.Background(), "SELECT status FROM reminders WHERE id = ?", reminderID)
	if err := row.Scan(&status); err != nil {
		t.Fatalf("read reminder status: %v", err)
	}

	return status
}

func TestCreateMedicationStoresEmptyCustomLeads(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := medTestNow()

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	med := medTestMedication(testChatID, "No leads", medClock(t, seedClockMorning))
	med.CustomLeads = nil

	created, err := store.CreateMedication(ctx, med, now)
	if err != nil {
		t.Fatalf("create medication: %v", err)
	}

	if created.CustomLeads == nil || len(created.CustomLeads) != 0 {
		t.Fatalf("custom leads = %#v, want empty non-nil", created.CustomLeads)
	}

	var stored string

	row := store.db.QueryRowContext(ctx, "SELECT custom_leads FROM medications WHERE id = ?", created.ID)
	if err := row.Scan(&stored); err != nil {
		t.Fatalf("read custom leads: %v", err)
	}

	if stored != "[]" {
		t.Fatalf("stored custom leads = %q, want []", stored)
	}
}
