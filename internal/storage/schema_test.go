package storage

import "testing"

func TestSchemaHasIntakeLookupIndexes(t *testing.T) {
	store := newTestStore(t)

	for _, name := range []string{"idx_reminders_intake", "idx_reminder_message_items_intake"} {
		if countRows(t, store,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?", name) != 1 {
			t.Errorf("index %q is missing", name)
		}
	}
}
