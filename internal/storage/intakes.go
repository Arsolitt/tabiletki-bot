package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const (
	intkColumns = `id, chat_id, medication_id, local_date, clock, dose, scheduled_at, status, ` +
		`notified_at, resolved_at, missed_at, missed_cutoff_at, created_at`

	intkSelectByID = `SELECT ` + intkColumns + ` FROM intakes WHERE id = ?`
	intkFindID     = `SELECT id FROM intakes WHERE medication_id = ? AND local_date = ? AND clock = ?`
	intkInsert     = `INSERT OR IGNORE INTO intakes (chat_id, medication_id, local_date, clock, dose, ` +
		`scheduled_at, status, notified_at, resolved_at, missed_at, missed_cutoff_at, created_at) ` +
		`VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	intkCloseUpdate    = `UPDATE intakes SET status = ?, resolved_at = ? WHERE id = ?`
	intkCancelByIntake = `UPDATE reminders SET status = ? WHERE intake_id = ? AND status = ?`

	intkOverdue = `status IN (?, ?) AND ((missed_cutoff_at IS NOT NULL AND missed_cutoff_at <= ?) OR ` +
		`(status = ? AND scheduled_at <= ?))`
	intkCancelOverdue = `UPDATE reminders SET status = ? WHERE status = ? AND intake_id IN ` +
		`(SELECT id FROM intakes WHERE ` + intkOverdue + `)`
	intkMarkMissed = `UPDATE intakes SET status = ?, missed_at = ? WHERE ` + intkOverdue

	intkFutureOpen             = `status IN (?, ?) AND scheduled_at > ?`
	intkMessageIDsByMedication = `SELECT DISTINCT rm.id FROM reminder_message_items rmi ` +
		`JOIN reminder_messages rm ON rm.id = rmi.message_id ` +
		`JOIN intakes i ON i.id = rmi.intake_id ` +
		`WHERE i.medication_id = ? AND i.chat_id = ? AND i.status IN (?, ?) AND i.scheduled_at > ? ` +
		`AND rm.telegram_message_id <> 0 ORDER BY rm.id`
	intkMessageIDsByUser = `SELECT DISTINCT rm.id FROM reminder_message_items rmi ` +
		`JOIN reminder_messages rm ON rm.id = rmi.message_id ` +
		`JOIN intakes i ON i.id = rmi.intake_id ` +
		`WHERE i.chat_id = ? AND i.status IN (?, ?) AND i.scheduled_at > ? ` +
		`AND rm.telegram_message_id <> 0 ORDER BY rm.id`
	intkDeleteByMedication = `DELETE FROM intakes WHERE medication_id = ? AND chat_id = ? AND ` + intkFutureOpen
	intkDeleteByUser       = `DELETE FROM intakes WHERE chat_id = ? AND ` + intkFutureOpen

	intkOpenOrFuture = `SELECT COUNT(*) FROM intakes WHERE medication_id = ? AND ` +
		`(status IN (?, ?) OR scheduled_at > ?)`

	intkHistory = `SELECT i.local_date, i.clock, i.dose, i.status, i.missed_at, m.name ` +
		`FROM intakes i JOIN medications m ON m.id = i.medication_id ` +
		`WHERE i.chat_id = ? AND i.status IN (?, ?, ?) AND i.local_date BETWEEN ? AND ? ` +
		`ORDER BY i.local_date DESC, i.clock, m.name`

	intkAdherence = `SELECT m.id, m.name, COUNT(*), SUM(CASE WHEN i.status = ? THEN 1 ELSE 0 END) ` +
		`FROM intakes i JOIN medications m ON m.id = i.medication_id ` +
		`WHERE i.chat_id = ? AND i.status IN (?, ?, ?) AND i.local_date BETWEEN ? AND ? ` +
		`GROUP BY m.id, m.name ORDER BY m.name`
)

func (s *Store) EnsureIntake(ctx context.Context, in domain.Intake) (domain.Intake, error) {
	createdAt := in.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}

	status := in.Status
	if status == "" {
		status = domain.IntakePending
	}

	result, err := s.db.ExecContext(ctx, intkInsert,
		in.ChatID, in.MedicationID, in.LocalDate.String(), in.Clock.String(), in.Dose,
		fmtTime(in.ScheduledAt), string(status), intkNullTime(in.NotifiedAt), intkNullTime(in.ResolvedAt),
		intkNullTime(in.MissedAt), intkNullTime(in.MissedCutoffAt), fmtTime(createdAt))
	if err != nil {
		return domain.Intake{}, fmt.Errorf("insert intake: %w", err)
	}

	inserted, err := result.RowsAffected()
	if err != nil {
		return domain.Intake{}, fmt.Errorf("count inserted intakes: %w", err)
	}
	if inserted > 0 {
		id, err := result.LastInsertId()
		if err != nil {
			return domain.Intake{}, fmt.Errorf("inserted intake id: %w", err)
		}

		return s.GetIntake(ctx, id)
	}

	var id int64
	row := s.db.QueryRowContext(ctx, intkFindID, in.MedicationID, in.LocalDate.String(), in.Clock.String())
	if err := row.Scan(&id); err != nil {
		return domain.Intake{}, fmt.Errorf("find existing intake: %w", err)
	}

	return s.GetIntake(ctx, id)
}

func (s *Store) GetIntake(ctx context.Context, intakeID int64) (domain.Intake, error) {
	row := s.db.QueryRowContext(ctx, intkSelectByID, intakeID)
	in, err := intkScanIntake(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Intake{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Intake{}, fmt.Errorf("get intake %d: %w", intakeID, err)
	}

	return in, nil
}

func (s *Store) CloseIntake(
	ctx context.Context,
	chatID, intakeID int64,
	to domain.IntakeStatus,
	now time.Time,
) (domain.Intake, error) {
	if to != domain.IntakeTaken && to != domain.IntakeSkipped {
		return domain.Intake{}, domain.ErrInvalidTransition
	}

	in, err := s.GetIntake(ctx, intakeID)
	if err != nil {
		return domain.Intake{}, err
	}
	if in.ChatID != chatID {
		return domain.Intake{}, domain.ErrForbidden
	}
	if in.Status == to {
		return in, nil
	}
	if !in.Status.CanTransition(to) {
		return domain.Intake{}, domain.ErrInvalidTransition
	}

	return s.intkCloseIntake(ctx, intakeID, to, now)
}

func (s *Store) MarkOverdueIntakesMissed(ctx context.Context, now time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin missed transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	nowText := fmtTime(now)
	cutoffText := fmtTime(now.Add(-domain.OverdueWindow))
	if _, err := tx.ExecContext(ctx, intkCancelOverdue,
		string(domain.ReminderCancelled), string(domain.ReminderScheduled),
		string(domain.IntakePending), string(domain.IntakeNotified), nowText,
		string(domain.IntakePending), cutoffText); err != nil {
		return 0, fmt.Errorf("cancel overdue reminders: %w", err)
	}

	result, err := tx.ExecContext(ctx, intkMarkMissed,
		string(domain.IntakeMissed), nowText,
		string(domain.IntakePending), string(domain.IntakeNotified), nowText,
		string(domain.IntakePending), cutoffText)
	if err != nil {
		return 0, fmt.Errorf("mark overdue intakes missed: %w", err)
	}

	moved, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count missed intakes: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit missed transaction: %w", err)
	}

	return moved, nil
}

func (s *Store) ResetFutureScheduleByMedication(
	ctx context.Context,
	chatID, medID int64,
	now time.Time,
) ([]int64, error) {
	scope := []any{medID, chatID}

	return s.intkResetFuture(ctx, now, intkMessageIDsByMedication, scope, intkDeleteByMedication, scope)
}

func (s *Store) ResetFutureScheduleByUser(ctx context.Context, chatID int64, now time.Time) ([]int64, error) {
	return s.intkResetFuture(ctx, now, intkMessageIDsByUser, []any{chatID}, intkDeleteByUser, []any{chatID})
}

func (s *Store) HasOpenOrFutureIntakes(ctx context.Context, medID int64, now time.Time) (bool, error) {
	var count int
	row := s.db.QueryRowContext(ctx, intkOpenOrFuture, medID,
		string(domain.IntakePending), string(domain.IntakeNotified), fmtTime(now))
	if err := row.Scan(&count); err != nil {
		return false, fmt.Errorf("check intakes of medication %d: %w", medID, err)
	}

	return count > 0, nil
}

func (s *Store) History(
	ctx context.Context,
	chatID int64,
	from, to domain.LocalDate,
) ([]domain.DayHistoryEntry, error) {
	rows, err := s.db.QueryContext(ctx, intkHistory, chatID,
		string(domain.IntakeTaken), string(domain.IntakeSkipped), string(domain.IntakeMissed),
		from.String(), to.String())
	if err != nil {
		return nil, fmt.Errorf("query history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []domain.DayHistoryEntry
	for rows.Next() {
		var (
			dateRaw, clockRaw, dose, status, medName string
			missedRaw                                sql.NullString
		)
		if err := rows.Scan(&dateRaw, &clockRaw, &dose, &status, &missedRaw, &medName); err != nil {
			return nil, fmt.Errorf("scan history row: %w", err)
		}

		entry, err := intkHistoryEntry(dateRaw, clockRaw, dose, status, medName, missedRaw)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("history rows: %w", err)
	}

	return entries, nil
}

func (s *Store) Adherence(
	ctx context.Context,
	chatID int64,
	from, to domain.LocalDate,
) ([]domain.AdherenceStat, error) {
	rows, err := s.db.QueryContext(ctx, intkAdherence,
		string(domain.IntakeTaken), chatID,
		string(domain.IntakeTaken), string(domain.IntakeSkipped), string(domain.IntakeMissed),
		from.String(), to.String())
	if err != nil {
		return nil, fmt.Errorf("query adherence: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var stats []domain.AdherenceStat
	for rows.Next() {
		var stat domain.AdherenceStat
		if err := rows.Scan(&stat.MedicationID, &stat.MedName, &stat.Due, &stat.Taken); err != nil {
			return nil, fmt.Errorf("scan adherence row: %w", err)
		}
		stats = append(stats, stat)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("adherence rows: %w", err)
	}

	return stats, nil
}

func (s *Store) intkCloseIntake(
	ctx context.Context,
	intakeID int64,
	to domain.IntakeStatus,
	now time.Time,
) (domain.Intake, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Intake{}, fmt.Errorf("begin close transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, intkCloseUpdate, string(to), fmtTime(now), intakeID); err != nil {
		return domain.Intake{}, fmt.Errorf("close intake %d: %w", intakeID, err)
	}
	if _, err := tx.ExecContext(ctx, intkCancelByIntake,
		string(domain.ReminderCancelled), intakeID, string(domain.ReminderScheduled)); err != nil {
		return domain.Intake{}, fmt.Errorf("cancel reminders of intake %d: %w", intakeID, err)
	}

	row := tx.QueryRowContext(ctx, intkSelectByID, intakeID)
	closed, err := intkScanIntake(row.Scan)
	if err != nil {
		return domain.Intake{}, fmt.Errorf("read closed intake %d: %w", intakeID, err)
	}
	if err := tx.Commit(); err != nil {
		return domain.Intake{}, fmt.Errorf("commit close transaction: %w", err)
	}

	return closed, nil
}

func (s *Store) intkResetFuture(
	ctx context.Context,
	now time.Time,
	messageQuery string,
	messageScope []any,
	deleteQuery string,
	deleteScope []any,
) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin reset transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	messages, err := intkMessageIDs(ctx, tx, messageQuery, intkResetArgs(messageScope, now)...)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, deleteQuery, intkResetArgs(deleteScope, now)...); err != nil {
		return nil, fmt.Errorf("delete future intakes: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit reset transaction: %w", err)
	}

	return messages, nil
}

func intkResetArgs(scope []any, now time.Time) []any {
	tail := []any{string(domain.IntakePending), string(domain.IntakeNotified), fmtTime(now)}
	args := make([]any, 0, len(scope)+len(tail))
	args = append(args, scope...)

	return append(args, tail...)
}

func intkMessageIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query reminder messages: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan reminder message id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reminder message rows: %w", err)
	}

	return ids, nil
}

func intkHistoryEntry(
	dateRaw, clockRaw, dose, status, medName string,
	missedRaw sql.NullString,
) (domain.DayHistoryEntry, error) {
	date, err := domain.ParseLocalDateISO(dateRaw)
	if err != nil {
		return domain.DayHistoryEntry{}, fmt.Errorf("parse history date %q: %w", dateRaw, err)
	}
	clock, err := domain.ParseClock(clockRaw)
	if err != nil {
		return domain.DayHistoryEntry{}, fmt.Errorf("parse history clock %q: %w", clockRaw, err)
	}
	var missedAt *time.Time
	if err := intkAssignTime(&missedAt, missedRaw); err != nil {
		return domain.DayHistoryEntry{}, err
	}

	intakeStatus := domain.IntakeStatus(status)

	return domain.DayHistoryEntry{
		LocalDate: date,
		Clock:     clock,
		MedName:   medName,
		Dose:      dose,
		Status:    intakeStatus,
		TakenLate: intakeStatus == domain.IntakeTaken && missedAt != nil,
	}, nil
}

func intkScanIntake(scan func(dest ...any) error) (domain.Intake, error) {
	var (
		in                                                     domain.Intake
		localDate, clock, dose, scheduledAt, status, createdAt string
		notifiedRaw, resolvedRaw, missedRaw, missedCutoffRaw   sql.NullString
	)
	if err := scan(&in.ID, &in.ChatID, &in.MedicationID, &localDate, &clock, &dose, &scheduledAt,
		&status, &notifiedRaw, &resolvedRaw, &missedRaw, &missedCutoffRaw, &createdAt); err != nil {
		return domain.Intake{}, err
	}

	date, err := domain.ParseLocalDateISO(localDate)
	if err != nil {
		return domain.Intake{}, fmt.Errorf("parse intake date %q: %w", localDate, err)
	}
	clockValue, err := domain.ParseClock(clock)
	if err != nil {
		return domain.Intake{}, fmt.Errorf("parse intake clock %q: %w", clock, err)
	}
	scheduled, err := parseTime(scheduledAt)
	if err != nil {
		return domain.Intake{}, fmt.Errorf("parse intake schedule %q: %w", scheduledAt, err)
	}
	created, err := parseTime(createdAt)
	if err != nil {
		return domain.Intake{}, fmt.Errorf("parse intake creation %q: %w", createdAt, err)
	}

	in.LocalDate = date
	in.Clock = clockValue
	in.Dose = dose
	in.ScheduledAt = scheduled
	in.Status = domain.IntakeStatus(status)
	in.CreatedAt = created
	if err := intkAssignTime(&in.NotifiedAt, notifiedRaw); err != nil {
		return domain.Intake{}, err
	}
	if err := intkAssignTime(&in.ResolvedAt, resolvedRaw); err != nil {
		return domain.Intake{}, err
	}
	if err := intkAssignTime(&in.MissedAt, missedRaw); err != nil {
		return domain.Intake{}, err
	}
	if err := intkAssignTime(&in.MissedCutoffAt, missedCutoffRaw); err != nil {
		return domain.Intake{}, err
	}

	return in, nil
}

func intkAssignTime(dst **time.Time, raw sql.NullString) error {
	if !raw.Valid {
		return nil
	}
	parsed, err := parseTime(raw.String)
	if err != nil {
		return fmt.Errorf("parse stored time %q: %w", raw.String, err)
	}
	*dst = &parsed

	return nil
}

func intkNullTime(value *time.Time) any {
	if value == nil {
		return nil
	}

	return fmtTime(*value)
}
