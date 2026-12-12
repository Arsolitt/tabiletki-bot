package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

type CommitSent struct {
	Cutoff      time.Time
	SentAt      time.Time
	Kind        domain.ReminderKind
	ReminderIDs []int64
	IntakeIDs   []int64
	Repeats     []domain.Reminder
	MessageID   int64
	TelegramID  int
}

type Snooze struct {
	FireAt    time.Time
	Now       time.Time
	IntakeIDs []int64
	ChatID    int64
}

func (s *Store) EnsureReminder(ctx context.Context, rem domain.Reminder) (domain.Reminder, bool, error) {
	created := rem.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	query := "INSERT OR IGNORE INTO reminders (chat_id, intake_id, kind, lead_minutes, repeat_index, " +
		"fire_at, status, sent_at, message_id, snooze_group_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
	if rem.Kind == domain.ReminderSnooze {
		query = "INSERT INTO reminders (chat_id, intake_id, kind, lead_minutes, repeat_index, " +
			"fire_at, status, sent_at, message_id, snooze_group_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
	}
	result, err := s.db.ExecContext(ctx, query,
		rem.ChatID, rem.IntakeID, string(rem.Kind), rem.LeadMinutes, rem.RepeatIndex,
		fmtTime(rem.FireAt), string(rem.Status), remNullTime(rem.SentAt), remNullInt(rem.MessageID),
		rem.SnoozeGroupID, fmtTime(created))
	if err != nil {
		return domain.Reminder{}, false, fmt.Errorf("insert reminder: %w", err)
	}
	if rem.Kind != domain.ReminderSnooze {
		affected, err := result.RowsAffected()
		if err != nil {
			return domain.Reminder{}, false, fmt.Errorf("count inserted reminders: %w", err)
		}
		if affected == 0 {
			stored, err := s.remReminderByKey(ctx, rem)
			if err != nil {
				return domain.Reminder{}, false, err
			}
			return stored, false, nil
		}
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Reminder{}, false, fmt.Errorf("read reminder id: %w", err)
	}
	stored, err := s.remReminderByID(ctx, id)
	if err != nil {
		return domain.Reminder{}, false, err
	}
	return stored, true, nil
}

func (s *Store) ListDueReminders(ctx context.Context, now time.Time) ([]domain.DueReminder, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT r.id, r.intake_id, r.chat_id, r.kind, r.lead_minutes, r.repeat_index, r.fire_at, "+
			"r.snooze_group_id, i.scheduled_at, i.local_date, i.clock, i.dose, m.id, m.name, m.note, "+
			"u.timezone, u.delivery_status "+
			"FROM reminders r "+
			"JOIN intakes i ON i.id = r.intake_id "+
			"JOIN medications m ON m.id = i.medication_id "+
			"JOIN users u ON u.chat_id = r.chat_id "+
			"WHERE r.status = ? AND r.fire_at <= ? AND i.status IN (?, ?) AND m.status = ? "+
			"ORDER BY r.fire_at, r.id",
		string(domain.ReminderScheduled), fmtTime(now),
		string(domain.IntakePending), string(domain.IntakeNotified), string(domain.MedStatusActive))
	if err != nil {
		return nil, fmt.Errorf("query due reminders: %w", err)
	}
	defer rows.Close()

	var due []domain.DueReminder
	for rows.Next() {
		item, err := remScanDue(rows.Scan)
		if err != nil {
			return nil, err
		}
		due = append(due, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read due reminders: %w", err)
	}
	return due, nil
}

func (s *Store) SetRemindersStatus(
	ctx context.Context,
	ids []int64,
	status domain.ReminderStatus,
	now time.Time,
) error {
	for _, id := range ids {
		if err := s.remSetReminderStatus(ctx, id, status, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateReminderMessage(ctx context.Context, msg domain.ReminderMessage) (int64, error) {
	created := msg.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin reminder message transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx,
		"INSERT INTO reminder_messages (chat_id, telegram_message_id, kind, intake_clock, scheduled_at, "+
			"lead_minutes, delivered_at, created_at) VALUES (?, 0, ?, ?, ?, ?, NULL, ?)",
		msg.ChatID, string(msg.Kind), msg.IntakeClock.String(), fmtTime(msg.ScheduledAt),
		msg.LeadMinutes, fmtTime(created))
	if err != nil {
		return 0, fmt.Errorf("insert reminder message: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read reminder message id: %w", err)
	}
	for _, item := range msg.Items {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO reminder_message_items (message_id, intake_id, position, med_name, dose, note, "+
				"is_last_in_course) VALUES (?, ?, ?, ?, ?, ?, ?)",
			id, item.IntakeID, item.Position, item.MedName, item.Dose, item.Note,
			remBoolInt(item.IsLastInCourse)); err != nil {
			return 0, fmt.Errorf("insert reminder message item %d: %w", item.IntakeID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit reminder message: %w", err)
	}
	return id, nil
}

func (s *Store) DeleteReminderMessage(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM reminder_messages WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete reminder message %d: %w", id, err)
	}
	return nil
}

func (s *Store) CommitReminderSent(ctx context.Context, in CommitSent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reminder commit transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		"UPDATE reminder_messages SET telegram_message_id = ?, delivered_at = ? WHERE id = ?",
		in.TelegramID, fmtTime(in.SentAt), in.MessageID); err != nil {
		return fmt.Errorf("mark reminder message %d delivered: %w", in.MessageID, err)
	}
	for _, id := range in.ReminderIDs {
		if _, err := tx.ExecContext(ctx,
			"UPDATE reminders SET status = ?, sent_at = ?, message_id = ? WHERE id = ? AND status = ?",
			string(domain.ReminderSent), fmtTime(in.SentAt), in.MessageID, id,
			string(domain.ReminderScheduled)); err != nil {
			return fmt.Errorf("mark reminder %d sent: %w", id, err)
		}
	}
	if in.Kind == domain.ReminderFinal {
		if err := remCommitFinal(ctx, tx, in); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit reminder delivery: %w", err)
	}
	return nil
}

func (s *Store) GetReminderMessage(ctx context.Context, id int64) (domain.ReminderMessage, error) {
	msg, err := s.remMessageByID(ctx, id)
	if err != nil {
		return domain.ReminderMessage{}, err
	}
	items, err := s.remMessageItems(ctx, id)
	if err != nil {
		return domain.ReminderMessage{}, err
	}
	msg.Items = items
	return msg, nil
}

func (s *Store) MessagesWithIntakes(ctx context.Context, intakeIDs []int64) ([]int64, error) {
	if len(intakeIDs) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(intakeIDs)
	if err != nil {
		return nil, fmt.Errorf("encode intake ids: %w", err)
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT DISTINCT m.id FROM reminder_messages m "+
			"JOIN reminder_message_items it ON it.message_id = m.id "+
			"WHERE m.telegram_message_id <> 0 AND it.intake_id IN (SELECT value FROM json_each(?)) "+
			"ORDER BY m.id", string(encoded))
	if err != nil {
		return nil, fmt.Errorf("query messages with intakes: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan message id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read messages with intakes: %w", err)
	}
	return ids, nil
}

func (s *Store) CreateSnooze(ctx context.Context, in Snooze) error {
	if len(in.IntakeIDs) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin snooze transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, intakeID := range in.IntakeIDs {
		if err := remRequireIntakeOwner(ctx, tx, intakeID, in.ChatID); err != nil {
			return err
		}
	}

	var groupID int64
	if err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(snooze_group_id), 0) + 1 FROM reminders").Scan(&groupID); err != nil {
		return fmt.Errorf("next snooze group: %w", err)
	}
	created := in.Now
	if created.IsZero() {
		created = time.Now()
	}
	fireAt := fmtTime(in.FireAt)
	cutoff := fmtTime(in.FireAt.Add(domain.RepeatInterval))
	for _, intakeID := range in.IntakeIDs {
		if _, err := tx.ExecContext(ctx,
			"UPDATE reminders SET status = ? WHERE intake_id = ? AND status = ?",
			string(domain.ReminderCancelled), intakeID, string(domain.ReminderScheduled)); err != nil {
			return fmt.Errorf("cancel reminders of intake %d: %w", intakeID, err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO reminders (chat_id, intake_id, kind, lead_minutes, repeat_index, fire_at, "+
				"status, sent_at, message_id, snooze_group_id, created_at) "+
				"VALUES (?, ?, ?, 0, 0, ?, ?, NULL, NULL, ?, ?)",
			in.ChatID, intakeID, string(domain.ReminderSnooze), fireAt,
			string(domain.ReminderScheduled), groupID, fmtTime(created)); err != nil {
			return fmt.Errorf("insert snooze reminder for intake %d: %w", intakeID, err)
		}
		if err := remExtendCutoff(ctx, tx, intakeID, cutoff); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit snooze: %w", err)
	}
	return nil
}

func (s *Store) PruneUnsentReminderMessages(ctx context.Context, olderThan time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		"DELETE FROM reminder_messages WHERE telegram_message_id = 0 AND created_at < ?",
		fmtTime(olderThan))
	if err != nil {
		return 0, fmt.Errorf("prune unsent reminder messages: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count pruned reminder messages: %w", err)
	}
	return removed, nil
}

func (s *Store) remReminderByID(ctx context.Context, id int64) (domain.Reminder, error) {
	row := s.db.QueryRowContext(ctx,
		"SELECT id, chat_id, intake_id, kind, lead_minutes, repeat_index, fire_at, status, sent_at, "+
			"message_id, snooze_group_id, created_at FROM reminders WHERE id = ?", id)
	stored, err := remScanReminder(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Reminder{}, fmt.Errorf("reminder %d: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Reminder{}, fmt.Errorf("read reminder %d: %w", id, err)
	}
	return stored, nil
}

func (s *Store) remReminderByKey(ctx context.Context, rem domain.Reminder) (domain.Reminder, error) {
	row := s.db.QueryRowContext(ctx,
		"SELECT id, chat_id, intake_id, kind, lead_minutes, repeat_index, fire_at, status, sent_at, "+
			"message_id, snooze_group_id, created_at FROM reminders "+
			"WHERE intake_id = ? AND kind = ? AND lead_minutes = ? AND repeat_index = ?",
		rem.IntakeID, string(rem.Kind), rem.LeadMinutes, rem.RepeatIndex)
	stored, err := remScanReminder(row.Scan)
	if err != nil {
		return domain.Reminder{}, fmt.Errorf("read stored reminder of intake %d: %w", rem.IntakeID, err)
	}
	return stored, nil
}

func (s *Store) remSetReminderStatus(ctx context.Context, id int64, status domain.ReminderStatus, now time.Time) error {
	query := "UPDATE reminders SET status = ? WHERE id = ? AND status = ?"
	args := []any{string(status), id, string(domain.ReminderScheduled)}
	if status == domain.ReminderSent {
		query = "UPDATE reminders SET status = ?, sent_at = ? WHERE id = ? AND status = ?"
		args = []any{string(status), fmtTime(now), id, string(domain.ReminderScheduled)}
	}
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("set reminder %d status: %w", id, err)
	}
	return nil
}

func (s *Store) remMessageByID(ctx context.Context, id int64) (domain.ReminderMessage, error) {
	var (
		kind, clock, scheduledAt, createdAt string
		deliveredAt                         sql.NullString
		msg                                 domain.ReminderMessage
	)
	row := s.db.QueryRowContext(ctx,
		"SELECT id, chat_id, telegram_message_id, kind, intake_clock, scheduled_at, lead_minutes, "+
			"delivered_at, created_at FROM reminder_messages WHERE id = ?", id)
	if err := row.Scan(&msg.ID, &msg.ChatID, &msg.TelegramMessageID, &kind, &clock, &scheduledAt,
		&msg.LeadMinutes, &deliveredAt, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ReminderMessage{}, fmt.Errorf("reminder message %d: %w", id, domain.ErrNotFound)
		}
		return domain.ReminderMessage{}, fmt.Errorf("read reminder message %d: %w", id, err)
	}
	parsedClock, err := domain.ParseClock(clock)
	if err != nil {
		return domain.ReminderMessage{}, fmt.Errorf("parse reminder message %d clock: %w", id, err)
	}
	msg.Kind = domain.ReminderKind(kind)
	msg.IntakeClock = parsedClock
	if msg.ScheduledAt, err = parseTime(scheduledAt); err != nil {
		return domain.ReminderMessage{}, fmt.Errorf("parse reminder message %d schedule: %w", id, err)
	}
	if msg.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.ReminderMessage{}, fmt.Errorf("parse reminder message %d creation: %w", id, err)
	}
	if deliveredAt.Valid {
		if msg.DeliveredAt, err = parseTime(deliveredAt.String); err != nil {
			return domain.ReminderMessage{}, fmt.Errorf("parse reminder message %d delivery: %w", id, err)
		}
	}
	return msg, nil
}

func (s *Store) remMessageItems(ctx context.Context, messageID int64) ([]domain.ReminderMessageItem, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT it.intake_id, it.position, it.med_name, it.dose, it.note, it.is_last_in_course, "+
			"i.status, i.resolved_at, i.missed_at "+
			"FROM reminder_message_items it JOIN intakes i ON i.id = it.intake_id "+
			"WHERE it.message_id = ? ORDER BY it.position", messageID)
	if err != nil {
		return nil, fmt.Errorf("query reminder message %d items: %w", messageID, err)
	}
	defer rows.Close()

	var items []domain.ReminderMessageItem
	for rows.Next() {
		item, err := remScanMessageItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read reminder message %d items: %w", messageID, err)
	}
	return items, nil
}

func remRequireIntakeOwner(ctx context.Context, tx *sql.Tx, intakeID, chatID int64) error {
	var owner int64
	if err := tx.QueryRowContext(ctx,
		"SELECT chat_id FROM intakes WHERE id = ?", intakeID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("intake %d: %w", intakeID, domain.ErrNotFound)
		}
		return fmt.Errorf("read intake %d owner: %w", intakeID, err)
	}
	if owner != chatID {
		return fmt.Errorf("intake %d: %w", intakeID, domain.ErrForbidden)
	}
	return nil
}

func remCommitFinal(ctx context.Context, tx *sql.Tx, in CommitSent) error {
	cutoff := fmtTime(in.Cutoff)
	sentAt := fmtTime(in.SentAt)
	for _, id := range in.IntakeIDs {
		if _, err := tx.ExecContext(ctx,
			"UPDATE intakes SET status = ?, notified_at = ?, "+
				"missed_cutoff_at = CASE WHEN missed_cutoff_at IS NULL OR missed_cutoff_at < ? "+
				"THEN ? ELSE missed_cutoff_at END WHERE id = ? AND status = ?",
			string(domain.IntakeNotified), sentAt, cutoff, cutoff, id,
			string(domain.IntakePending)); err != nil {
			return fmt.Errorf("notify intake %d: %w", id, err)
		}
	}
	for _, repeat := range in.Repeats {
		created := repeat.CreatedAt
		if created.IsZero() {
			created = in.SentAt
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO reminders (chat_id, intake_id, kind, lead_minutes, repeat_index, "+
				"fire_at, status, sent_at, message_id, snooze_group_id, created_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)",
			repeat.ChatID, repeat.IntakeID, string(repeat.Kind), repeat.LeadMinutes,
			repeat.RepeatIndex, fmtTime(repeat.FireAt), string(domain.ReminderScheduled),
			repeat.SnoozeGroupID, fmtTime(created)); err != nil {
			return fmt.Errorf("insert repeat reminder of intake %d: %w", repeat.IntakeID, err)
		}
	}
	return nil
}

func remExtendCutoff(ctx context.Context, tx *sql.Tx, intakeID int64, cutoff string) error {
	if _, err := tx.ExecContext(ctx,
		"UPDATE intakes SET missed_cutoff_at = CASE WHEN missed_cutoff_at IS NULL "+
			"OR missed_cutoff_at < ? THEN ? ELSE missed_cutoff_at END WHERE id = ?",
		cutoff, cutoff, intakeID); err != nil {
		return fmt.Errorf("extend intake %d cutoff: %w", intakeID, err)
	}
	return nil
}

func remScanReminder(scan func(dest ...any) error) (domain.Reminder, error) {
	var (
		kind, status, fireAt, createdAt string
		sentAt                          sql.NullString
		messageID                       sql.NullInt64
		rem                             domain.Reminder
	)
	if err := scan(&rem.ID, &rem.ChatID, &rem.IntakeID, &kind, &rem.LeadMinutes, &rem.RepeatIndex,
		&fireAt, &status, &sentAt, &messageID, &rem.SnoozeGroupID, &createdAt); err != nil {
		return domain.Reminder{}, err
	}
	rem.Kind = domain.ReminderKind(kind)
	rem.Status = domain.ReminderStatus(status)
	parsed, err := parseTime(fireAt)
	if err != nil {
		return domain.Reminder{}, fmt.Errorf("parse reminder fire time: %w", err)
	}
	rem.FireAt = parsed
	if rem.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.Reminder{}, fmt.Errorf("parse reminder creation time: %w", err)
	}
	if sentAt.Valid {
		if rem.SentAt, err = remTimePtr(sentAt.String); err != nil {
			return domain.Reminder{}, fmt.Errorf("parse reminder sent time: %w", err)
		}
	}
	if messageID.Valid {
		id := messageID.Int64
		rem.MessageID = &id
	}
	return rem, nil
}

func remScanDue(scan func(dest ...any) error) (domain.DueReminder, error) {
	var (
		kind, fireAt, scheduledAt, localDate, clock, delivery string
		due                                                   domain.DueReminder
	)
	if err := scan(&due.ReminderID, &due.IntakeID, &due.ChatID, &kind, &due.LeadMinutes,
		&due.RepeatIndex, &fireAt, &due.SnoozeGroupID, &scheduledAt, &localDate, &clock, &due.Dose,
		&due.MedicationID, &due.MedName, &due.Note, &due.Timezone, &delivery); err != nil {
		return domain.DueReminder{}, fmt.Errorf("scan due reminder: %w", err)
	}
	due.Kind = domain.ReminderKind(kind)
	due.DeliveryStatus = domain.UserDeliveryStatus(delivery)
	parsed, err := parseTime(fireAt)
	if err != nil {
		return domain.DueReminder{}, fmt.Errorf("parse due reminder fire time: %w", err)
	}
	due.FireAt = parsed
	if due.ScheduledAt, err = parseTime(scheduledAt); err != nil {
		return domain.DueReminder{}, fmt.Errorf("parse due reminder schedule: %w", err)
	}
	if due.LocalDate, err = domain.ParseLocalDateISO(localDate); err != nil {
		return domain.DueReminder{}, fmt.Errorf("parse due reminder date: %w", err)
	}
	if due.IntakeClock, err = domain.ParseClock(clock); err != nil {
		return domain.DueReminder{}, fmt.Errorf("parse due reminder clock: %w", err)
	}
	return due, nil
}

func remScanMessageItem(scan func(dest ...any) error) (domain.ReminderMessageItem, error) {
	var (
		status           string
		resolved, missed sql.NullString
		last             int
		item             domain.ReminderMessageItem
	)
	if err := scan(&item.IntakeID, &item.Position, &item.MedName, &item.Dose, &item.Note, &last,
		&status, &resolved, &missed); err != nil {
		return domain.ReminderMessageItem{}, fmt.Errorf("scan reminder message item: %w", err)
	}
	item.IsLastInCourse = last != 0
	item.IntakeStatus = domain.IntakeStatus(status)
	var err error
	if resolved.Valid {
		if item.ResolvedAt, err = remTimePtr(resolved.String); err != nil {
			return domain.ReminderMessageItem{}, fmt.Errorf("parse item resolved time: %w", err)
		}
	}
	if missed.Valid {
		if item.MissedAt, err = remTimePtr(missed.String); err != nil {
			return domain.ReminderMessageItem{}, fmt.Errorf("parse item missed time: %w", err)
		}
	}
	return item, nil
}

func remTimePtr(value string) (*time.Time, error) {
	parsed, err := parseTime(value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func remNullTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return fmtTime(*value)
}

func remNullInt(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func remBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
