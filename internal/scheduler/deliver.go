package scheduler

import (
	"context"
	"errors"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/schedule"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
)

func (s *Scheduler) deliver(
	ctx context.Context,
	now time.Time,
	meds map[int64]domain.Medication,
) error {
	due, err := s.store.ListDueReminders(ctx, now)
	if err != nil {
		return err
	}

	blocked := make(map[int64]struct{})
	expired := make([]int64, 0, len(due))
	rest := make([]domain.DueReminder, 0, len(due))

	for _, row := range due {
		if row.DeliveryStatus == domain.DeliveryBlocked {
			expired = append(expired, row.ReminderID)
			blocked[row.ChatID] = struct{}{}

			continue
		}

		rest = append(rest, row)
	}

	selected, stale := schedule.PickDue(rest, now)
	for _, row := range stale {
		expired = append(expired, row.ReminderID)
	}

	if len(expired) > 0 {
		if err := s.store.SetRemindersStatus(ctx, expired, domain.ReminderExpired, now); err != nil {
			return err
		}
	}

	for _, chunk := range schedule.GroupAndSplit(selected, domain.MaxMedsPerMessage) {
		if _, ok := blocked[chunk[0].ChatID]; ok {
			continue
		}

		wasBlocked, err := s.deliverChunk(ctx, now, chunk, meds)
		if err != nil {
			return err
		}
		if wasBlocked {
			blocked[chunk[0].ChatID] = struct{}{}
		}
	}

	for chatID := range blocked {
		if _, err := s.store.ResetFutureScheduleByUser(ctx, chatID, now); err != nil {
			return err
		}
	}

	return nil
}

func (s *Scheduler) deliverChunk(
	ctx context.Context,
	now time.Time,
	chunk []domain.DueReminder,
	meds map[int64]domain.Medication,
) (bool, error) {
	msg := buildMessage(now, chunk, meds)

	id, err := s.store.CreateReminderMessage(ctx, msg)
	if err != nil {
		return false, err
	}
	msg.ID = id

	loc, ok := s.location(ctx, chunk[0].Timezone)
	if !ok {
		return false, s.store.DeleteReminderMessage(ctx, id)
	}

	tgID, err := s.sender.Send(ctx, msg.ChatID, s.texts.Render(msg, loc), s.texts.Buttons(msg))
	if errors.Is(err, sender.ErrUserBlocked) {
		return true, s.store.DeleteReminderMessage(ctx, id)
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "deliver reminder failed", "chat_id", msg.ChatID, "error", err)

		return false, s.store.DeleteReminderMessage(ctx, id)
	}

	return false, s.store.CommitReminderSent(ctx, buildCommit(now, msg, chunk, tgID))
}

func buildMessage(
	now time.Time,
	chunk []domain.DueReminder,
	meds map[int64]domain.Medication,
) domain.ReminderMessage {
	first := chunk[0]
	status := domain.IntakeNotified
	if first.Kind == domain.ReminderEarly {
		status = domain.IntakePending
	}

	items := make([]domain.ReminderMessageItem, 0, len(chunk))
	for position, row := range chunk {
		items = append(items, domain.ReminderMessageItem{
			IntakeID:       row.IntakeID,
			Position:       position,
			MedName:        row.MedName,
			Dose:           row.Dose,
			Note:           row.Note,
			IntakeStatus:   status,
			IsLastInCourse: lastInCourse(meds, row),
		})
	}

	return domain.ReminderMessage{
		CreatedAt:   now,
		DeliveredAt: now,
		ScheduledAt: first.ScheduledAt,
		Kind:        first.Kind,
		Items:       items,
		IntakeClock: first.IntakeClock,
		ChatID:      first.ChatID,
		LeadMinutes: first.LeadMinutes,
	}
}

func buildCommit(
	now time.Time,
	msg domain.ReminderMessage,
	chunk []domain.DueReminder,
	tgID int,
) storage.CommitSent {
	commit := storage.CommitSent{
		SentAt:      now,
		Kind:        msg.Kind,
		ReminderIDs: make([]int64, 0, len(chunk)),
		IntakeIDs:   make([]int64, 0, len(chunk)),
		MessageID:   msg.ID,
		TelegramID:  tgID,
	}

	for _, row := range chunk {
		commit.ReminderIDs = append(commit.ReminderIDs, row.ReminderID)
		commit.IntakeIDs = append(commit.IntakeIDs, row.IntakeID)
	}

	if msg.Kind != domain.ReminderFinal {
		return commit
	}

	commit.Cutoff = schedule.MissedCutoff(msg.ScheduledAt, msg.LeadMinutes, now)
	commit.Repeats = buildRepeats(now, msg, chunk)

	return commit
}

func buildRepeats(now time.Time, msg domain.ReminderMessage, chunk []domain.DueReminder) []domain.Reminder {
	times := schedule.RepeatTimes(msg.ScheduledAt, msg.LeadMinutes)

	var repeats []domain.Reminder

	for _, row := range chunk {
		for index, fireAt := range times {
			if fireAt.Before(now) {
				continue
			}

			repeats = append(repeats, domain.Reminder{
				FireAt:      fireAt,
				CreatedAt:   now,
				Kind:        domain.ReminderRepeat,
				Status:      domain.ReminderScheduled,
				ChatID:      row.ChatID,
				IntakeID:    row.IntakeID,
				LeadMinutes: msg.LeadMinutes,
				RepeatIndex: index + 1,
			})
		}
	}

	return repeats
}

func lastInCourse(meds map[int64]domain.Medication, row domain.DueReminder) bool {
	med, ok := meds[row.MedicationID]
	if !ok {
		return false
	}

	return schedule.IsLastIntakeOfCourse(med, row.LocalDate, row.IntakeClock)
}
