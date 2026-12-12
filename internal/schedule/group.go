package schedule

import (
	"cmp"
	"slices"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

type groupKey struct {
	ScheduledAt time.Time
	FireAt      time.Time
	Kind        domain.ReminderKind
	ChatID      int64
}

func GroupAndSplit(rows []domain.DueReminder, maxPerMessage int) [][]domain.DueReminder {
	if maxPerMessage <= 0 {
		maxPerMessage = domain.MaxMedsPerMessage
	}

	keys := make([]groupKey, 0, len(rows))
	groups := make(map[groupKey][]domain.DueReminder, len(rows))

	for _, row := range rows {
		key := groupKey{
			ScheduledAt: row.ScheduledAt,
			FireAt:      row.FireAt,
			Kind:        row.Kind,
			ChatID:      row.ChatID,
		}

		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}

		groups[key] = append(groups[key], row)
	}

	ordered := make([]groupedRows, 0, len(keys))
	for _, key := range keys {
		group := slices.Clone(groups[key])
		slices.SortStableFunc(group, compareGroupRows)
		ordered = append(ordered, groupedRows{key: key, rows: group})
	}

	slices.SortStableFunc(ordered, compareGroups)

	var messages [][]domain.DueReminder

	for _, group := range ordered {
		for chunk := range slices.Chunk(group.rows, maxPerMessage) {
			messages = append(messages, slices.Clone(chunk))
		}
	}

	return messages
}

type groupedRows struct {
	rows []domain.DueReminder
	key  groupKey
}

func compareGroupRows(a, b domain.DueReminder) int {
	if c := cmp.Compare(a.MedName, b.MedName); c != 0 {
		return c
	}

	return cmp.Compare(a.IntakeID, b.IntakeID)
}

func compareGroups(a, b groupedRows) int {
	if c := cmp.Compare(a.key.ChatID, b.key.ChatID); c != 0 {
		return c
	}

	if c := a.key.FireAt.Compare(b.key.FireAt); c != 0 {
		return c
	}

	if c := cmp.Compare(string(a.key.Kind), string(b.key.Kind)); c != 0 {
		return c
	}

	return cmp.Compare(a.rows[0].LeadMinutes, b.rows[0].LeadMinutes)
}
