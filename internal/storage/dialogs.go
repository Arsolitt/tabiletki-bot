package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const dlgTable = "dialog_states"

func (s *Store) GetDialog(ctx context.Context, chatID int64) (domain.Dialog, error) {
	var state domain.DialogState
	var payload, updatedAt string
	err := s.db.QueryRowContext(ctx,
		"SELECT state, payload, updated_at FROM "+dlgTable+" WHERE chat_id = ?", chatID).
		Scan(&state, &payload, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Dialog{ChatID: chatID, State: domain.DialogIdle}, nil
	}
	if err != nil {
		return domain.Dialog{}, fmt.Errorf("load dialog: %w", err)
	}
	at, err := parseTime(updatedAt)
	if err != nil {
		return domain.Dialog{}, fmt.Errorf("parse dialog updated at: %w", err)
	}
	return domain.Dialog{ChatID: chatID, State: state, Payload: payload, UpdatedAt: at}, nil
}

func (s *Store) SaveDialog(ctx context.Context, d domain.Dialog, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin dialog transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	current := domain.DialogIdle
	err = tx.QueryRowContext(ctx, "SELECT state FROM "+dlgTable+" WHERE chat_id = ?", d.ChatID).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load dialog state: %w", err)
	}
	if !current.CanTransition(d.State) {
		return fmt.Errorf("dialog %q to %q: %w", current, d.State, domain.ErrInvalidTransition)
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO "+dlgTable+" (chat_id, state, payload, updated_at) VALUES (?, ?, ?, ?) "+
			"ON CONFLICT(chat_id) DO UPDATE SET state = excluded.state, "+
			"payload = excluded.payload, updated_at = excluded.updated_at",
		d.ChatID, d.State, d.Payload, fmtTime(now)); err != nil {
		return fmt.Errorf("save dialog: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit dialog transaction: %w", err)
	}
	return nil
}

func (s *Store) DeleteDialog(ctx context.Context, chatID int64) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM "+dlgTable+" WHERE chat_id = ?", chatID); err != nil {
		return fmt.Errorf("delete dialog: %w", err)
	}
	return nil
}
