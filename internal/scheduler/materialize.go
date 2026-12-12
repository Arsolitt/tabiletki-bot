package scheduler

import (
	"context"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/schedule"
)

type planKey struct {
	LocalDate   domain.LocalDate
	Clock       domain.LocalTime
	LeadMinutes int
}

func (s *Scheduler) materialize(
	ctx context.Context,
	now, from time.Time,
	full bool,
	users map[int64]domain.User,
	meds []domain.Medication,
) error {
	to := now.Add(s.horizon)
	catchUp := now.Add(domain.OverdueWindow)

	for _, med := range meds {
		user, ok := users[med.ChatID]
		if !ok || user.DeliveryStatus == domain.DeliveryBlocked {
			continue
		}

		loc, ok := s.location(ctx, user.Timezone)
		if !ok {
			continue
		}

		planned := schedule.PlanByFireAt(med, user.DefaultLeadMinutes, loc, from, to)
		if full {
			planned = mergePlans(planned,
				schedule.PlanByIntakeTime(med, user.DefaultLeadMinutes, loc, now, catchUp))
		}

		if err := s.ensure(ctx, now, med, planned); err != nil {
			return err
		}
	}

	return nil
}

func (s *Scheduler) ensure(
	ctx context.Context,
	now time.Time,
	med domain.Medication,
	planned []schedule.PlannedReminder,
) error {
	for _, plan := range planned {
		intake, err := s.store.EnsureIntake(ctx, domain.Intake{
			ScheduledAt:  plan.ScheduledAt,
			CreatedAt:    now,
			Dose:         plan.Dose,
			Status:       domain.IntakePending,
			LocalDate:    plan.LocalDate,
			Clock:        plan.Clock,
			ChatID:       med.ChatID,
			MedicationID: med.ID,
		})
		if err != nil {
			return err
		}

		if _, _, err := s.store.EnsureReminder(ctx, domain.Reminder{
			FireAt:      plan.FireAt,
			CreatedAt:   now,
			Kind:        plan.Kind,
			Status:      domain.ReminderScheduled,
			ChatID:      med.ChatID,
			IntakeID:    intake.ID,
			LeadMinutes: plan.LeadMinutes,
		}); err != nil {
			return err
		}
	}

	return nil
}

func mergePlans(first, second []schedule.PlannedReminder) []schedule.PlannedReminder {
	merged := make([]schedule.PlannedReminder, 0, len(first)+len(second))
	seen := make(map[planKey]struct{}, len(first)+len(second))

	for _, plan := range first {
		merged = appendPlan(merged, seen, plan)
	}
	for _, plan := range second {
		merged = appendPlan(merged, seen, plan)
	}

	return merged
}

func appendPlan(
	merged []schedule.PlannedReminder,
	seen map[planKey]struct{},
	plan schedule.PlannedReminder,
) []schedule.PlannedReminder {
	key := planKey{LocalDate: plan.LocalDate, Clock: plan.Clock, LeadMinutes: plan.LeadMinutes}
	if _, ok := seen[key]; ok {
		return merged
	}
	seen[key] = struct{}{}

	return append(merged, plan)
}
