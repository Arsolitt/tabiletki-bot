package schedule

import (
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func RepeatTimes(scheduledAt time.Time, finalLeadMinutes int) []time.Time {
	first := scheduledAt
	if finalLeadMinutes == 0 {
		first = scheduledAt.Add(domain.RepeatInterval)
	}

	times := make([]time.Time, 0, domain.MaxRepeats)
	at := first

	for range domain.MaxRepeats {
		times = append(times, at)
		at = at.Add(domain.RepeatInterval)
	}

	return times
}

func MissedCutoff(scheduledAt time.Time, finalLeadMinutes int, deliveredAt time.Time) time.Time {
	repeats := RepeatTimes(scheduledAt, finalLeadMinutes)
	lastRepeat := repeats[len(repeats)-1].Add(domain.RepeatInterval)
	lateDelivery := deliveredAt.Add(domain.RepeatInterval)

	if lateDelivery.After(lastRepeat) {
		return lateDelivery
	}

	return lastRepeat
}
