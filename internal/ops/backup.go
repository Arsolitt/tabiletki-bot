package ops

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type SnapshotFunc func(ctx context.Context) error

type BackupRunner struct {
	snapshot SnapshotFunc
	logger   *slog.Logger
	interval time.Duration
}

func NewBackupRunner(interval time.Duration, snapshot SnapshotFunc, logger *slog.Logger) (*BackupRunner, error) {
	if interval <= 0 {
		return nil, errors.New("backup interval must be positive")
	}

	if snapshot == nil {
		return nil, errors.New("backup snapshot must not be nil")
	}

	if logger == nil {
		logger = slog.Default()
	}

	return &BackupRunner{snapshot: snapshot, logger: logger, interval: interval}, nil
}

func (r *BackupRunner) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			r.take(ctx)
		}
	}
}

func (r *BackupRunner) take(ctx context.Context) {
	err := r.snapshot(ctx)
	if err == nil {
		return
	}

	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return
	}

	r.logger.ErrorContext(ctx, "database snapshot failed", "error", err)
}
