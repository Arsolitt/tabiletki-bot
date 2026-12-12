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

const (
	medColumns = "id, chat_id, name, note, day_pattern, weekday_mask, start_date, end_date, " +
		"custom_leads, status, created_at, updated_at"
	medSelectMedication = "SELECT " + medColumns + " FROM medications"
)

func (s *Store) CreateMedication(
	ctx context.Context, med domain.Medication, now time.Time,
) (domain.Medication, error) {
	if err := domain.ValidateMedication(med); err != nil {
		return domain.Medication{}, err
	}

	leads, err := domain.NormalizeCustomLeads(med.CustomLeads)
	if err != nil {
		return domain.Medication{}, err
	}

	if leads == nil {
		leads = []int{}
	}

	encodedLeads, err := medEncodeLeads(leads)
	if err != nil {
		return domain.Medication{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("begin create medication: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	var count int

	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM medications WHERE chat_id = ?", med.ChatID).Scan(&count); err != nil {
		return domain.Medication{}, fmt.Errorf("count medications: %w", err)
	}

	if count >= domain.MaxMedicationsPerUser {
		return domain.Medication{}, domain.ErrLimitReached
	}

	stamp := fmtTime(now)

	result, err := tx.ExecContext(ctx,
		"INSERT INTO medications "+
			"(chat_id, name, note, day_pattern, weekday_mask, start_date, end_date, custom_leads, status, "+
			"created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		med.ChatID, med.Name, med.Note, string(med.DayPattern), int64(med.WeekdayMask),
		medDateValue(med.StartDate), medDateValue(med.EndDate), encodedLeads, string(domain.MedStatusActive),
		stamp, stamp)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("insert medication: %w", err)
	}

	medID, err := result.LastInsertId()
	if err != nil {
		return domain.Medication{}, fmt.Errorf("medication id: %w", err)
	}

	times := make([]domain.MedicationTime, 0, len(med.Times))

	for position, slot := range med.Times {
		timeID, err := medInsertTime(ctx, tx, medID, position, slot)
		if err != nil {
			return domain.Medication{}, err
		}

		times = append(times, domain.MedicationTime{
			ID:       timeID,
			Position: position,
			Clock:    slot.Clock,
			Dose:     slot.Dose,
		})
	}

	if err := tx.Commit(); err != nil {
		return domain.Medication{}, fmt.Errorf("commit create medication: %w", err)
	}

	return domain.Medication{
		CreatedAt:   now.UTC(),
		UpdatedAt:   now.UTC(),
		StartDate:   med.StartDate,
		EndDate:     med.EndDate,
		Name:        med.Name,
		Note:        med.Note,
		DayPattern:  med.DayPattern,
		Status:      domain.MedStatusActive,
		Times:       times,
		CustomLeads: leads,
		ID:          medID,
		ChatID:      med.ChatID,
		WeekdayMask: med.WeekdayMask,
	}, nil
}

func (s *Store) UpdateMedication(
	ctx context.Context, med domain.Medication, now time.Time,
) (domain.Medication, error) {
	if err := domain.ValidateMedication(med); err != nil {
		return domain.Medication{}, err
	}

	leads, err := domain.NormalizeCustomLeads(med.CustomLeads)
	if err != nil {
		return domain.Medication{}, err
	}

	if leads == nil {
		leads = []int{}
	}

	encodedLeads, err := medEncodeLeads(leads)
	if err != nil {
		return domain.Medication{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("begin update medication: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	stored, err := medScanMedication(tx.QueryRowContext(ctx,
		medSelectMedication+" WHERE id = ? AND chat_id = ?", med.ID, med.ChatID).Scan)
	if err != nil {
		return domain.Medication{}, medDataError(err)
	}

	stamp := fmtTime(now)

	if _, err := tx.ExecContext(ctx,
		"UPDATE medications SET name = ?, note = ?, day_pattern = ?, weekday_mask = ?, start_date = ?, "+
			"end_date = ?, custom_leads = ?, updated_at = ? WHERE id = ? AND chat_id = ?",
		med.Name, med.Note, string(med.DayPattern), int64(med.WeekdayMask),
		medDateValue(med.StartDate), medDateValue(med.EndDate), encodedLeads, stamp, med.ID, med.ChatID); err != nil {
		return domain.Medication{}, fmt.Errorf("update medication: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		"DELETE FROM medication_times WHERE medication_id = ?", med.ID); err != nil {
		return domain.Medication{}, fmt.Errorf("delete medication times: %w", err)
	}

	times := make([]domain.MedicationTime, 0, len(med.Times))

	for position, slot := range med.Times {
		timeID, err := medInsertTime(ctx, tx, med.ID, position, slot)
		if err != nil {
			return domain.Medication{}, err
		}

		times = append(times, domain.MedicationTime{
			ID:       timeID,
			Position: position,
			Clock:    slot.Clock,
			Dose:     slot.Dose,
		})
	}

	if err := tx.Commit(); err != nil {
		return domain.Medication{}, fmt.Errorf("commit update medication: %w", err)
	}

	stored.Name = med.Name
	stored.Note = med.Note
	stored.DayPattern = med.DayPattern
	stored.WeekdayMask = med.WeekdayMask
	stored.StartDate = med.StartDate
	stored.EndDate = med.EndDate
	stored.CustomLeads = leads
	stored.Times = times
	stored.UpdatedAt = now.UTC()

	return stored, nil
}

func (s *Store) GetMedication(ctx context.Context, chatID, medID int64) (domain.Medication, error) {
	return medGetMedication(ctx, s.db, chatID, medID)
}

func medGetMedication(ctx context.Context, q queryer, chatID, medID int64) (domain.Medication, error) {
	med, err := medScanMedication(q.QueryRowContext(ctx,
		medSelectMedication+" WHERE id = ? AND chat_id = ?", medID, chatID).Scan)
	if err != nil {
		return domain.Medication{}, medDataError(err)
	}

	meds, err := medLoadTimes(ctx, q, []domain.Medication{med})
	if err != nil {
		return domain.Medication{}, err
	}

	return meds[0], nil
}

func (s *Store) ListMedications(
	ctx context.Context, chatID int64, statuses ...domain.MedicationStatus,
) ([]domain.Medication, error) {
	query := medSelectMedication + " WHERE chat_id = ?"

	args := make([]any, 0, len(statuses)+1)
	args = append(args, chatID)

	if len(statuses) > 0 {
		encoded, err := json.Marshal(statuses)
		if err != nil {
			return nil, fmt.Errorf("encode medication statuses: %w", err)
		}

		query += " AND status IN (SELECT value FROM json_each(?))"
		args = append(args, string(encoded))
	}

	query += " ORDER BY name, id"

	return medLoadMedications(ctx, s.db, query, args)
}

func (s *Store) ListAllMedications(
	ctx context.Context, statuses ...domain.MedicationStatus,
) ([]domain.Medication, error) {
	query := medSelectMedication

	args := make([]any, 0, len(statuses))

	if len(statuses) > 0 {
		encoded, err := json.Marshal(statuses)
		if err != nil {
			return nil, fmt.Errorf("encode medication statuses: %w", err)
		}

		query += " WHERE status IN (SELECT value FROM json_each(?))"
		args = append(args, string(encoded))
	}

	query += " ORDER BY chat_id, id"

	return medLoadMedications(ctx, s.db, query, args)
}

func (s *Store) CountMedications(ctx context.Context, chatID int64) (int, error) {
	var count int

	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM medications WHERE chat_id = ?", chatID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count medications: %w", err)
	}

	return count, nil
}

func (s *Store) TransitionMedicationStatus(
	ctx context.Context, chatID, medID int64, to domain.MedicationStatus, now time.Time,
) (domain.Medication, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("begin transition medication: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	current, err := medGetMedication(ctx, tx, chatID, medID)
	if err != nil {
		return domain.Medication{}, err
	}

	if current.Status == to {
		return current, nil
	}

	if _, err := current.Status.Transition(to); err != nil {
		return domain.Medication{}, err
	}

	result, err := tx.ExecContext(ctx,
		"UPDATE medications SET status = ?, updated_at = ? WHERE id = ? AND chat_id = ?",
		string(to), fmtTime(now), medID, chatID)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("transition medication: %w", err)
	}

	if err := usrRequireChanged(result); err != nil {
		return domain.Medication{}, err
	}

	if current.Status == domain.MedStatusActive {
		if err := medStopReminders(ctx, tx, medID, now); err != nil {
			return domain.Medication{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return domain.Medication{}, fmt.Errorf("commit transition medication: %w", err)
	}

	current.Status = to
	current.UpdatedAt = now.UTC()

	return current, nil
}

func (s *Store) ResumeMedication(
	ctx context.Context, chatID, medID int64, endDate *domain.LocalDate, now time.Time,
) (domain.Medication, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("begin resume medication: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	current, err := medGetMedication(ctx, tx, chatID, medID)
	if err != nil {
		return domain.Medication{}, err
	}

	if !current.Status.IsArchived() {
		return domain.Medication{}, domain.ErrInvalidTransition
	}

	if _, err := current.Status.Transition(domain.MedStatusActive); err != nil {
		return domain.Medication{}, err
	}

	result, err := tx.ExecContext(ctx,
		"UPDATE medications SET status = ?, end_date = ?, updated_at = ? WHERE id = ? AND chat_id = ?",
		string(domain.MedStatusActive), medDateValue(endDate), fmtTime(now), medID, chatID)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("resume medication: %w", err)
	}

	if err := usrRequireChanged(result); err != nil {
		return domain.Medication{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.Medication{}, fmt.Errorf("commit resume medication: %w", err)
	}

	current.Status = domain.MedStatusActive
	current.EndDate = endDate
	current.UpdatedAt = now.UTC()

	return current, nil
}

func medInsertTime(
	ctx context.Context, tx *sql.Tx, medID int64, position int, slot domain.MedicationTime,
) (int64, error) {
	result, err := tx.ExecContext(ctx,
		"INSERT INTO medication_times (medication_id, position, clock, dose) VALUES (?, ?, ?, ?)",
		medID, position, slot.Clock.String(), slot.Dose)
	if err != nil {
		return 0, fmt.Errorf("insert medication time: %w", err)
	}

	timeID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("medication time id: %w", err)
	}

	return timeID, nil
}

func medStopReminders(ctx context.Context, tx *sql.Tx, medID int64, now time.Time) error {
	if _, err := tx.ExecContext(ctx,
		"UPDATE reminders SET status = ? WHERE status = ? AND intake_id IN "+
			"(SELECT id FROM intakes WHERE medication_id = ?)",
		string(domain.ReminderCancelled), string(domain.ReminderScheduled), medID); err != nil {
		return fmt.Errorf("cancel medication reminders: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		"DELETE FROM intakes WHERE medication_id = ? AND scheduled_at > ? AND status IN (?, ?)",
		medID, fmtTime(now), string(domain.IntakePending), string(domain.IntakeNotified)); err != nil {
		return fmt.Errorf("delete future medication intakes: %w", err)
	}

	return nil
}

func medLoadMedications(ctx context.Context, db queryer, query string, args []any) ([]domain.Medication, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list medications: %w", err)
	}

	defer func() {
		_ = rows.Close()
	}()

	meds := make([]domain.Medication, 0)

	for rows.Next() {
		med, err := medScanMedication(rows.Scan)
		if err != nil {
			return nil, medDataError(err)
		}

		meds = append(meds, med)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list medications: %w", err)
	}

	return medLoadTimes(ctx, db, meds)
}

func medLoadTimes(ctx context.Context, db queryer, meds []domain.Medication) ([]domain.Medication, error) {
	if len(meds) == 0 {
		return meds, nil
	}

	positions := make(map[int64]int, len(meds))
	ids := make([]int64, 0, len(meds))

	for index, med := range meds {
		positions[med.ID] = index
		ids = append(ids, med.ID)
	}

	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("encode medication ids: %w", err)
	}

	rows, err := db.QueryContext(ctx,
		"SELECT id, medication_id, position, clock, dose FROM medication_times "+
			"WHERE medication_id IN (SELECT value FROM json_each(?)) ORDER BY medication_id, position",
		string(encoded))
	if err != nil {
		return nil, fmt.Errorf("list medication times: %w", err)
	}

	defer func() {
		_ = rows.Close()
	}()

	for rows.Next() {
		var (
			slot  domain.MedicationTime
			medID int64
			clock string
		)

		if err := rows.Scan(&slot.ID, &medID, &slot.Position, &clock, &slot.Dose); err != nil {
			return nil, fmt.Errorf("scan medication time: %w", err)
		}

		parsed, err := domain.ParseClock(clock)
		if err != nil {
			return nil, fmt.Errorf("parse medication time: %w", err)
		}

		slot.Clock = parsed

		index, ok := positions[medID]
		if !ok {
			return nil, fmt.Errorf("medication time for unknown medication %d", medID)
		}

		meds[index].Times = append(meds[index].Times, slot)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list medication times: %w", err)
	}

	return meds, nil
}

func medScanMedication(scan func(dest ...any) error) (domain.Medication, error) {
	var (
		med        domain.Medication
		dayPattern string
		status     string
		encoded    string
		weekday    uint8
		startDate  sql.NullString
		endDate    sql.NullString
		createdAt  string
		updatedAt  string
	)

	if err := scan(&med.ID, &med.ChatID, &med.Name, &med.Note, &dayPattern, &weekday,
		&startDate, &endDate, &encoded, &status, &createdAt, &updatedAt); err != nil {
		return domain.Medication{}, err
	}

	created, err := parseTime(createdAt)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("parse medication created_at: %w", err)
	}

	updated, err := parseTime(updatedAt)
	if err != nil {
		return domain.Medication{}, fmt.Errorf("parse medication updated_at: %w", err)
	}

	leads, err := medDecodeLeads(encoded)
	if err != nil {
		return domain.Medication{}, err
	}

	if err := medDecodeDate(startDate, &med.StartDate); err != nil {
		return domain.Medication{}, err
	}

	if err := medDecodeDate(endDate, &med.EndDate); err != nil {
		return domain.Medication{}, err
	}

	med.DayPattern = domain.DayPatternKind(dayPattern)
	med.Status = domain.MedicationStatus(status)
	med.WeekdayMask = domain.WeekdayMask(weekday)
	med.CustomLeads = leads
	med.CreatedAt = created
	med.UpdatedAt = updated

	return med, nil
}

func medDecodeDate(value sql.NullString, target **domain.LocalDate) error {
	if !value.Valid {
		*target = nil
		return nil
	}

	date, err := domain.ParseLocalDateISO(value.String)
	if err != nil {
		return fmt.Errorf("parse medication date %q: %w", value.String, err)
	}

	*target = &date

	return nil
}

func medEncodeLeads(leads []int) (string, error) {
	encoded, err := json.Marshal(leads)
	if err != nil {
		return "", fmt.Errorf("encode custom leads: %w", err)
	}

	return string(encoded), nil
}

func medDecodeLeads(encoded string) ([]int, error) {
	leads := make([]int, 0)

	if encoded == "" {
		return leads, nil
	}

	if err := json.Unmarshal([]byte(encoded), &leads); err != nil {
		return nil, fmt.Errorf("parse custom leads: %w", err)
	}

	if leads == nil {
		leads = []int{}
	}

	return leads, nil
}

func medDateValue(date *domain.LocalDate) any {
	if date == nil {
		return nil
	}

	return date.String()
}

func medDataError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}

	return fmt.Errorf("scan medication: %w", err)
}
