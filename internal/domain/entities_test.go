package domain

import (
	"testing"
	"time"
)

func TestIntakeTakenLate(t *testing.T) {
	missedAt := time.Date(2026, time.March, 5, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		intake Intake
		want   bool
	}{
		{name: "taken after expiry", intake: Intake{Status: IntakeTaken, MissedAt: &missedAt}, want: true},
		{name: "taken on time", intake: Intake{Status: IntakeTaken}, want: false},
		{name: "missed", intake: Intake{Status: IntakeMissed, MissedAt: &missedAt}, want: false},
		{name: "skipped", intake: Intake{Status: IntakeSkipped, MissedAt: &missedAt}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.intake.TakenLate(); got != tt.want {
				t.Errorf("Intake.TakenLate() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestReminderMessageItemTakenLate(t *testing.T) {
	missedAt := time.Date(2026, time.March, 5, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		item ReminderMessageItem
		want bool
	}{
		{name: "taken after expiry", item: ReminderMessageItem{IntakeStatus: IntakeTaken, MissedAt: &missedAt},
			want: true},
		{name: "taken on time", item: ReminderMessageItem{IntakeStatus: IntakeTaken}, want: false},
		{name: "missed", item: ReminderMessageItem{IntakeStatus: IntakeMissed, MissedAt: &missedAt}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.item.TakenLate(); got != tt.want {
				t.Errorf("ReminderMessageItem.TakenLate() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestReminderMessageOpenItems(t *testing.T) {
	message := ReminderMessage{Items: []ReminderMessageItem{
		{IntakeID: 1, IntakeStatus: IntakePending},
		{IntakeID: 2, IntakeStatus: IntakeNotified},
		{IntakeID: 3, IntakeStatus: IntakeTaken},
		{IntakeID: 4, IntakeStatus: IntakeSkipped},
		{IntakeID: 5, IntakeStatus: IntakeMissed},
	}}

	open := message.OpenItems()
	if len(open) != 2 {
		t.Fatalf("OpenItems() returned %d items, want 2", len(open))
	}

	if open[0].IntakeID != 1 || open[1].IntakeID != 2 {
		t.Errorf("OpenItems() ids = %d, %d, want 1, 2", open[0].IntakeID, open[1].IntakeID)
	}

	closed := ReminderMessage{Items: []ReminderMessageItem{{IntakeID: 9, IntakeStatus: IntakeTaken}}}
	if got := closed.OpenItems(); len(got) != 0 {
		t.Errorf("OpenItems() on a closed message returned %d items, want 0", len(got))
	}

	if got := (ReminderMessage{}).OpenItems(); len(got) != 0 {
		t.Errorf("OpenItems() without items returned %d items, want 0", len(got))
	}
}

func TestAdherenceStatPercent(t *testing.T) {
	tests := []struct {
		name string
		stat AdherenceStat
		want int
	}{
		{name: "no due intakes", stat: AdherenceStat{Taken: 0, Due: 0}, want: 0},
		{name: "one of three", stat: AdherenceStat{Taken: 1, Due: 3}, want: 33},
		{name: "two of three", stat: AdherenceStat{Taken: 2, Due: 3}, want: 67},
		{name: "three of three", stat: AdherenceStat{Taken: 3, Due: 3}, want: 100},
		{name: "one of two", stat: AdherenceStat{Taken: 1, Due: 2}, want: 50},
		{name: "none taken", stat: AdherenceStat{Taken: 0, Due: 5}, want: 0},
		{name: "taken above due", stat: AdherenceStat{Taken: 4, Due: 3}, want: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.stat.Percent(); got != tt.want {
				t.Errorf("AdherenceStat.Percent() = %d, want %d", got, tt.want)
			}
		})
	}
}
