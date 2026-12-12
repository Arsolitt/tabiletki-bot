package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *Store) LastTickAt(ctx context.Context) (time.Time, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT last_tick_at FROM scheduler_state WHERE id = 1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("load last tick: %w", err)
	}
	at, err := parseTime(raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse last tick: %w", err)
	}
	return at, nil
}

func (s *Store) SaveLastTick(ctx context.Context, at time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO scheduler_state (id, last_tick_at) VALUES (1, ?) "+
			"ON CONFLICT(id) DO UPDATE SET last_tick_at = excluded.last_tick_at", fmtTime(at)); err != nil {
		return fmt.Errorf("save last tick: %w", err)
	}
	return nil
}
