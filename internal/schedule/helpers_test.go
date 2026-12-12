package schedule

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func mustLocation(t *testing.T, name string) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load location %q: %v", name, err)
	}

	return loc
}

const testYear = 2026

func date(month time.Month, day int) domain.LocalDate {
	return domain.LocalDate{Year: testYear, Month: month, Day: day}
}

func clock(hour, minute int) domain.LocalTime {
	return domain.LocalTime{Hour: hour, Minute: minute}
}

func utcTime(month time.Month, day, hour, minute int) time.Time {
	return time.Date(testYear, month, day, hour, minute, 0, 0, time.UTC)
}

func intakeAt(position, hour int) domain.MedicationTime {
	return domain.MedicationTime{Position: position, Clock: clock(hour, 0)}
}

func testMedication(id int64, status domain.MedicationStatus, times []domain.MedicationTime) domain.Medication {
	return domain.Medication{
		DayPattern:  domain.DayPatternEveryDay,
		WeekdayMask: domain.AllWeekdaysMask,
		Status:      status,
		Times:       times,
		ID:          id,
	}
}

type plannedWant struct {
	fireAt       time.Time
	scheduledAt  time.Time
	kind         domain.ReminderKind
	medicationID int64
	position     int
	lead         int
}

func assertPlanned(t *testing.T, got []PlannedReminder, want []plannedWant) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("planned reminders: got %d, want %d", len(got), len(want))
	}

	for i, expected := range want {
		row := got[i]

		if !row.FireAt.Equal(expected.fireAt) {
			t.Errorf("row %d fire at: got %s, want %s", i, row.FireAt, expected.fireAt)
		}

		if !row.ScheduledAt.Equal(expected.scheduledAt) {
			t.Errorf("row %d scheduled at: got %s, want %s", i, row.ScheduledAt, expected.scheduledAt)
		}

		if row.MedicationID != expected.medicationID {
			t.Errorf("row %d medication id: got %d, want %d", i, row.MedicationID, expected.medicationID)
		}

		if row.TimePosition != expected.position {
			t.Errorf("row %d position: got %d, want %d", i, row.TimePosition, expected.position)
		}

		if row.LeadMinutes != expected.lead {
			t.Errorf("row %d lead: got %d, want %d", i, row.LeadMinutes, expected.lead)
		}

		if row.Kind != expected.kind {
			t.Errorf("row %d kind: got %q, want %q", i, row.Kind, expected.kind)
		}
	}
}

func dueRow(
	chatID, intakeID int64,
	name string,
	kind domain.ReminderKind,
	scheduledAt, fireAt time.Time,
	lead int,
) domain.DueReminder {
	return domain.DueReminder{
		ScheduledAt: scheduledAt,
		FireAt:      fireAt,
		MedName:     name,
		Kind:        kind,
		ReminderID:  intakeID,
		IntakeID:    intakeID,
		ChatID:      chatID,
		LeadMinutes: lead,
	}
}
