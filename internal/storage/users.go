package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const DefaultTimezone = "Europe/Moscow"

const (
	usrColumns    = "chat_id, timezone, default_lead_minutes, delivery_status, created_at, updated_at"
	usrSelectUser = "SELECT " + usrColumns + " FROM users"
)

func (s *Store) TouchUser(ctx context.Context, chatID int64, now time.Time) (domain.User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.User{}, fmt.Errorf("begin touch user: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	stamp := fmtTime(now)

	result, err := tx.ExecContext(ctx,
		"INSERT INTO users (chat_id, timezone, default_lead_minutes, delivery_status, created_at, updated_at) "+
			"VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(chat_id) DO NOTHING",
		chatID, DefaultTimezone, domain.DefaultLeadMinutes, string(domain.DeliveryOK), stamp, stamp)
	if err != nil {
		return domain.User{}, fmt.Errorf("insert user: %w", err)
	}

	created, err := result.RowsAffected()
	if err != nil {
		return domain.User{}, fmt.Errorf("count inserted users: %w", err)
	}

	if created != 0 {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO dialog_states (chat_id, state, payload, updated_at) VALUES (?, ?, '', ?) "+
				"ON CONFLICT(chat_id) DO NOTHING",
			chatID, string(domain.DialogOnboardTZ), stamp); err != nil {
			return domain.User{}, fmt.Errorf("insert onboarding dialog: %w", err)
		}
	}

	user, err := usrGetUser(ctx, tx, chatID)
	if err != nil {
		return domain.User{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.User{}, fmt.Errorf("commit touch user: %w", err)
	}

	return user, nil
}

func (s *Store) GetUser(ctx context.Context, chatID int64) (domain.User, error) {
	return usrGetUser(ctx, s.db, chatID)
}

func usrGetUser(ctx context.Context, q queryer, chatID int64) (domain.User, error) {
	user, err := usrScanUser(q.QueryRowContext(ctx, usrSelectUser+" WHERE chat_id = ?", chatID).Scan)
	if err != nil {
		return domain.User{}, usrUserError(err)
	}

	return user, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.db.QueryContext(ctx, usrSelectUser+" ORDER BY chat_id")
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}

	defer func() {
		_ = rows.Close()
	}()

	users := make([]domain.User, 0)

	for rows.Next() {
		user, err := usrScanUser(rows.Scan)
		if err != nil {
			return nil, usrUserError(err)
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}

	return users, nil
}

func (s *Store) UpdateUserSettings(
	ctx context.Context, chatID int64, timezone string, leadMinutes int, now time.Time,
) error {
	if timezone == "" {
		return errors.New("empty timezone")
	}

	if err := domain.ValidateLeadMinutes(leadMinutes); err != nil {
		return err
	}

	result, err := s.db.ExecContext(ctx,
		"UPDATE users SET timezone = ?, default_lead_minutes = ?, updated_at = ? WHERE chat_id = ?",
		timezone, leadMinutes, fmtTime(now), chatID)
	if err != nil {
		return fmt.Errorf("update user settings: %w", err)
	}

	return usrRequireChanged(result)
}

func (s *Store) SetUserDeliveryStatus(
	ctx context.Context, chatID int64, to domain.UserDeliveryStatus, now time.Time,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin set delivery status: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	user, err := usrGetUser(ctx, tx, chatID)
	if err != nil {
		return err
	}

	if user.DeliveryStatus == to {
		return nil
	}

	next, err := user.DeliveryStatus.Transition(to)
	if err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx,
		"UPDATE users SET delivery_status = ?, updated_at = ? WHERE chat_id = ?",
		string(next), fmtTime(now), chatID)
	if err != nil {
		return fmt.Errorf("set delivery status: %w", err)
	}

	if err := usrRequireChanged(result); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit set delivery status: %w", err)
	}

	return nil
}

func (s *Store) DeleteUserData(ctx context.Context, chatID int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE chat_id = ?", chatID)
	if err != nil {
		return fmt.Errorf("delete user data: %w", err)
	}

	return usrRequireChanged(result)
}

func usrScanUser(scan func(dest ...any) error) (domain.User, error) {
	var (
		user        domain.User
		timezone    string
		leadMinutes int
		status      string
		createdAt   string
		updatedAt   string
	)

	if err := scan(&user.ChatID, &timezone, &leadMinutes, &status, &createdAt, &updatedAt); err != nil {
		return domain.User{}, err
	}

	created, err := parseTime(createdAt)
	if err != nil {
		return domain.User{}, fmt.Errorf("parse user created_at: %w", err)
	}

	updated, err := parseTime(updatedAt)
	if err != nil {
		return domain.User{}, fmt.Errorf("parse user updated_at: %w", err)
	}

	user.Timezone = timezone
	user.DefaultLeadMinutes = leadMinutes
	user.DeliveryStatus = domain.UserDeliveryStatus(status)
	user.CreatedAt = created
	user.UpdatedAt = updated

	return user, nil
}

func usrUserError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}

	return fmt.Errorf("scan user: %w", err)
}

func usrRequireChanged(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read affected rows: %w", err)
	}

	if affected == 0 {
		return domain.ErrNotFound
	}

	return nil
}
