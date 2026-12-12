package schedule

import (
	"cmp"
	"slices"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const planSlack = 10080 * time.Minute

type PlannedReminder struct {
	FireAt       time.Time
	ScheduledAt  time.Time
	Dose         string
	Kind         domain.ReminderKind
	Clock        domain.LocalTime
	LocalDate    domain.LocalDate
	MedicationID int64
	TimePosition int
	LeadMinutes  int
}

func EffectiveLeads(med domain.Medication, defaultLead int) []int {
	if len(med.CustomLeads) == 0 {
		return []int{defaultLead}
	}

	leads := slices.Clone(med.CustomLeads)
	slices.Sort(leads)
	slices.Reverse(leads)

	return leads
}

func MatchesDate(med domain.Medication, date domain.LocalDate) bool {
	if med.StartDate != nil && date.Compare(*med.StartDate) < 0 {
		return false
	}

	if med.EndDate != nil && date.Compare(*med.EndDate) > 0 {
		return false
	}

	if med.DayPattern == domain.DayPatternWeekdays {
		return med.WeekdayMask.Contains(date.Weekday())
	}

	return true
}

func IsLastIntakeOfCourse(med domain.Medication, date domain.LocalDate, clock domain.LocalTime) bool {
	if med.EndDate == nil || !MatchesDate(med, date) {
		return false
	}

	for _, at := range med.Times {
		if at.Clock.Compare(clock) > 0 {
			return false
		}
	}

	for next := date.AddDays(1); next.Compare(*med.EndDate) <= 0; next = next.AddDays(1) {
		if MatchesDate(med, next) {
			return false
		}
	}

	return true
}

func PlanByFireAt(
	med domain.Medication,
	defaultLead int,
	loc *time.Location,
	from, to time.Time,
) []PlannedReminder {
	if med.Status != domain.MedStatusActive {
		return nil
	}

	leads := EffectiveLeads(med, defaultLead)
	finalLead := leads[len(leads)-1]
	var planned []PlannedReminder

	for _, date := range plannedDates(med, loc, from, to) {
		for _, at := range med.Times {
			scheduled := ResolveLocalDateTime(date, at.Clock, loc)

			for _, lead := range leads {
				fireAt := scheduled.Add(-leadDuration(lead))
				if fireAt.Before(from) || fireAt.After(to) {
					continue
				}

				planned = append(planned, newPlannedReminder(med, at, date, scheduled, lead, finalLead))
			}
		}
	}

	return sortPlanned(planned)
}

func PlanByIntakeTime(
	med domain.Medication,
	defaultLead int,
	loc *time.Location,
	from, to time.Time,
) []PlannedReminder {
	if med.Status != domain.MedStatusActive {
		return nil
	}

	leads := EffectiveLeads(med, defaultLead)
	finalLead := leads[len(leads)-1]
	var planned []PlannedReminder

	for _, date := range plannedDates(med, loc, from, to) {
		for _, at := range med.Times {
			scheduled := ResolveLocalDateTime(date, at.Clock, loc)
			if !scheduled.After(from) || scheduled.After(to) {
				continue
			}

			for _, lead := range leads {
				planned = append(planned, newPlannedReminder(med, at, date, scheduled, lead, finalLead))
			}
		}
	}

	return sortPlanned(planned)
}

func plannedDates(med domain.Medication, loc *time.Location, from, to time.Time) []domain.LocalDate {
	last := domain.LocalDateIn(to.Add(planSlack), loc)
	var dates []domain.LocalDate

	for date := domain.LocalDateIn(from, loc); date.Compare(last) <= 0; date = date.AddDays(1) {
		if MatchesDate(med, date) {
			dates = append(dates, date)
		}
	}

	return dates
}

func newPlannedReminder(
	med domain.Medication,
	at domain.MedicationTime,
	date domain.LocalDate,
	scheduled time.Time,
	lead, finalLead int,
) PlannedReminder {
	kind := domain.ReminderEarly
	if lead == finalLead {
		kind = domain.ReminderFinal
	}

	return PlannedReminder{
		FireAt:       scheduled.Add(-leadDuration(lead)),
		ScheduledAt:  scheduled,
		Dose:         at.Dose,
		Kind:         kind,
		Clock:        at.Clock,
		LocalDate:    date,
		MedicationID: med.ID,
		TimePosition: at.Position,
		LeadMinutes:  lead,
	}
}

func leadDuration(minutes int) time.Duration {
	return time.Duration(minutes) * time.Minute
}

func sortPlanned(planned []PlannedReminder) []PlannedReminder {
	if len(planned) == 0 {
		return nil
	}

	slices.SortFunc(planned, comparePlanned)

	return planned
}

func comparePlanned(a, b PlannedReminder) int {
	if c := a.FireAt.Compare(b.FireAt); c != 0 {
		return c
	}

	if c := a.ScheduledAt.Compare(b.ScheduledAt); c != 0 {
		return c
	}

	if c := cmp.Compare(a.TimePosition, b.TimePosition); c != 0 {
		return c
	}

	return cmp.Compare(b.LeadMinutes, a.LeadMinutes)
}
