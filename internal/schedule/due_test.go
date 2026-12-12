package schedule

import (
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestPickDuePrefersFinal(t *testing.T) {
	now := utcTime(time.May, 10, 9, 0)
	scheduled := utcTime(time.May, 10, 9, 0)

	rows := []domain.DueReminder{
		dueRow(1, 10, "A", domain.ReminderEarly, scheduled, utcTime(time.May, 10, 7, 0), 120),
		dueRow(1, 10, "A", domain.ReminderEarly, scheduled, utcTime(time.May, 10, 8, 0), 60),
		dueRow(1, 10, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 8, 45), 15),
	}

	deliver, expire := PickDue(rows, now)

	if len(deliver) != 1 {
		t.Fatalf("delivered rows: got %d, want 1", len(deliver))
	}

	if deliver[0].Kind != domain.ReminderFinal {
		t.Errorf("delivered kind: got %q, want %q", deliver[0].Kind, domain.ReminderFinal)
	}

	if len(expire) != 2 {
		t.Errorf("expired rows: got %d, want 2", len(expire))
	}
}

func TestPickDueDeliversLatestRepeat(t *testing.T) {
	now := utcTime(time.May, 10, 9, 0)
	scheduled := utcTime(time.May, 10, 9, 0)

	rows := []domain.DueReminder{
		dueRow(1, 10, "A", domain.ReminderRepeat, scheduled, utcTime(time.May, 10, 8, 15), 15),
		dueRow(1, 10, "A", domain.ReminderRepeat, scheduled, utcTime(time.May, 10, 8, 30), 15),
	}

	deliver, expire := PickDue(rows, now)

	if len(deliver) != 1 {
		t.Fatalf("delivered rows: got %d, want 1", len(deliver))
	}

	if !deliver[0].FireAt.Equal(utcTime(time.May, 10, 8, 30)) {
		t.Errorf("delivered fire at: got %s, want %s", deliver[0].FireAt, utcTime(time.May, 10, 8, 30))
	}

	if len(expire) != 1 {
		t.Errorf("expired rows: got %d, want 1", len(expire))
	}
}

func TestPickDueExpiresStaleFinalIntake(t *testing.T) {
	now := utcTime(time.May, 10, 9, 0)
	scheduled := utcTime(time.May, 9, 20, 0)

	rows := []domain.DueReminder{
		dueRow(1, 10, "A", domain.ReminderRepeat, scheduled, utcTime(time.May, 9, 19, 15), 15),
		dueRow(1, 10, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 9, 19, 45), 15),
	}

	deliver, expire := PickDue(rows, now)

	if len(deliver) != 0 {
		t.Fatalf("delivered rows: got %d, want 0", len(deliver))
	}

	if len(expire) != 2 {
		t.Errorf("expired rows: got %d, want 2", len(expire))
	}
}

func TestPickDueKeepsIntakesIndependent(t *testing.T) {
	now := utcTime(time.May, 10, 9, 0)
	scheduled := utcTime(time.May, 10, 9, 0)

	rows := []domain.DueReminder{
		dueRow(1, 10, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 8, 45), 15),
		dueRow(1, 11, "B", domain.ReminderRepeat, scheduled, utcTime(time.May, 10, 8, 30), 15),
		dueRow(1, 11, "B", domain.ReminderRepeat, scheduled, utcTime(time.May, 10, 8, 45), 15),
	}

	deliver, expire := PickDue(rows, now)

	if len(deliver) != 2 {
		t.Fatalf("delivered rows: got %d, want 2", len(deliver))
	}

	byIntake := map[int64]domain.DueReminder{}
	for _, row := range deliver {
		byIntake[row.IntakeID] = row
	}

	if final, ok := byIntake[10]; !ok || final.Kind != domain.ReminderFinal {
		t.Errorf("intake 10 delivered: %+v", byIntake[10])
	}

	if repeat, ok := byIntake[11]; !ok || !repeat.FireAt.Equal(utcTime(time.May, 10, 8, 45)) {
		t.Errorf("intake 11 delivered: %+v", byIntake[11])
	}

	if len(expire) != 1 || expire[0].IntakeID != 11 {
		t.Errorf("expired rows: %+v", expire)
	}
}
