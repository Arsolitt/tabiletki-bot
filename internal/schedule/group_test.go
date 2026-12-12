package schedule

import (
	"fmt"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestGroupAndSplitSeparatesLeads(t *testing.T) {
	scheduled := utcTime(time.May, 10, 6, 0)

	rows := []domain.DueReminder{
		dueRow(1, 1, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 2, "B", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 0), 60),
	}

	messages := GroupAndSplit(rows, domain.MaxMedsPerMessage)

	if len(messages) != 2 {
		t.Fatalf("messages: got %d, want 2", len(messages))
	}

	for i, message := range messages {
		if len(message) != 1 {
			t.Errorf("message %d rows: got %d, want 1", i, len(message))
		}
	}
}

func TestGroupAndSplitKeepsCustomLeadAlone(t *testing.T) {
	scheduled := utcTime(time.May, 10, 6, 0)

	rows := []domain.DueReminder{
		dueRow(1, 1, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 2, "B", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 3, "C", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 0), 60),
	}

	messages := GroupAndSplit(rows, domain.MaxMedsPerMessage)

	if len(messages) != 2 {
		t.Fatalf("messages: got %d, want 2", len(messages))
	}

	if len(messages[0]) != 1 || messages[0][0].MedName != "C" {
		t.Fatalf("first message: got %+v, want the custom lead alone", messages[0])
	}

	if len(messages[1]) != 2 {
		t.Fatalf("second message rows: got %d, want 2", len(messages[1]))
	}
}

func TestGroupAndSplitSplitsLongGroups(t *testing.T) {
	scheduled := utcTime(time.May, 10, 6, 0)

	tests := []struct {
		name  string
		sizes []int
		rows  int
	}{
		{name: "six fit one message", rows: 6, sizes: []int{6}},
		{name: "seven need two messages", rows: 7, sizes: []int{6, 1}},
		{name: "thirteen need three messages", rows: 13, sizes: []int{6, 6, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := make([]domain.DueReminder, 0, tt.rows)
			for i := 1; i <= tt.rows; i++ {
				name := fmt.Sprintf("A%02d", i)
				rows = append(rows, dueRow(
					1,
					int64(i),
					name,
					domain.ReminderFinal,
					scheduled,
					utcTime(time.May, 10, 5, 45),
					15,
				))
			}

			messages := GroupAndSplit(rows, domain.MaxMedsPerMessage)

			if len(messages) != len(tt.sizes) {
				t.Fatalf("messages: got %d, want %d", len(messages), len(tt.sizes))
			}

			next := 1
			for i, size := range tt.sizes {
				if len(messages[i]) != size {
					t.Fatalf("message %d rows: got %d, want %d", i, len(messages[i]), size)
				}

				for _, row := range messages[i] {
					if row.IntakeID != int64(next) {
						t.Fatalf("message %d order: got intake %d, want %d", i, row.IntakeID, next)
					}

					next++
				}
			}
		})
	}
}

func TestGroupAndSplitUsesDefaultLimit(t *testing.T) {
	scheduled := utcTime(time.May, 10, 6, 0)
	rows := make([]domain.DueReminder, 0, 7)

	for i := 1; i <= 7; i++ {
		rows = append(rows, dueRow(
			1,
			int64(i),
			fmt.Sprintf("Med%d", i),
			domain.ReminderFinal,
			scheduled,
			utcTime(time.May, 10, 5, 45),
			15,
		))
	}

	messages := GroupAndSplit(rows, 0)

	if len(messages) != 2 {
		t.Fatalf("messages: got %d, want 2", len(messages))
	}

	if len(messages[0]) != 6 || len(messages[1]) != 1 {
		t.Fatalf("message sizes: got %d/%d, want 6/1", len(messages[0]), len(messages[1]))
	}
}

func TestGroupAndSplitOrdersMessages(t *testing.T) {
	rows := []domain.DueReminder{
		dueRow(2, 5, "B", domain.ReminderFinal, utcTime(time.May, 10, 6, 0), utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 4, "D", domain.ReminderFinal, utcTime(time.May, 10, 7, 0), utcTime(time.May, 10, 6, 45), 15),
		dueRow(1, 3, "C", domain.ReminderFinal, utcTime(time.May, 10, 6, 0), utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 1, "A", domain.ReminderEarly, utcTime(time.May, 10, 6, 0), utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 2, "E", domain.ReminderFinal, utcTime(time.May, 10, 7, 0), utcTime(time.May, 10, 5, 45), 75),
	}

	messages := GroupAndSplit(rows, domain.MaxMedsPerMessage)

	want := []string{"A", "C", "E", "D", "B"}
	if len(messages) != len(want) {
		t.Fatalf("messages: got %d, want %d", len(messages), len(want))
	}

	for i, name := range want {
		if len(messages[i]) != 1 || messages[i][0].MedName != name {
			t.Errorf("message %d: got %+v, want medication %q", i, messages[i], name)
		}
	}
}

func TestGroupAndSplitSortsInsideMessage(t *testing.T) {
	scheduled := utcTime(time.May, 10, 6, 0)

	rows := []domain.DueReminder{
		dueRow(1, 2, "B", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 5, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 45), 15),
		dueRow(1, 3, "A", domain.ReminderFinal, scheduled, utcTime(time.May, 10, 5, 45), 15),
	}

	messages := GroupAndSplit(rows, domain.MaxMedsPerMessage)

	if len(messages) != 1 {
		t.Fatalf("messages: got %d, want 1", len(messages))
	}

	wantIDs := []int64{3, 5, 2}
	for i, want := range wantIDs {
		if messages[0][i].IntakeID != want {
			t.Errorf("row %d: got intake %d, want %d", i, messages[0][i].IntakeID, want)
		}
	}

	if rows[0].IntakeID != 2 {
		t.Errorf("input rows reordered: first intake is %d", rows[0].IntakeID)
	}
}
