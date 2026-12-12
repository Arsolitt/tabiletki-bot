package schedule

import (
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func PickDue(rows []domain.DueReminder, now time.Time) ([]domain.DueReminder, []domain.DueReminder) {
	var deliver, expire []domain.DueReminder

	intakes := make([]int64, 0, len(rows))
	groups := make(map[int64][]domain.DueReminder, len(rows))

	for _, row := range rows {
		if _, ok := groups[row.IntakeID]; !ok {
			intakes = append(intakes, row.IntakeID)
		}

		groups[row.IntakeID] = append(groups[row.IntakeID], row)
	}

	for _, intakeID := range intakes {
		group := groups[intakeID]

		winner, ok := pickWinner(group, now)
		if !ok {
			expire = append(expire, group...)

			continue
		}

		deliver = append(deliver, group[winner])

		for i, row := range group {
			if i != winner {
				expire = append(expire, row)
			}
		}
	}

	return deliver, expire
}

func pickWinner(group []domain.DueReminder, now time.Time) (int, bool) {
	finalIdx := -1
	latestIdx := -1

	for i, row := range group {
		if latestIdx < 0 || row.FireAt.After(group[latestIdx].FireAt) {
			latestIdx = i
		}

		if row.Kind == domain.ReminderFinal && (finalIdx < 0 || row.FireAt.After(group[finalIdx].FireAt)) {
			finalIdx = i
		}
	}

	if finalIdx >= 0 {
		if group[finalIdx].ScheduledAt.Before(now.Add(-domain.OverdueWindow)) {
			return -1, false
		}

		return finalIdx, true
	}

	if latestIdx < 0 {
		return -1, false
	}

	return latestIdx, true
}
