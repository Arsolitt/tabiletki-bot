package ops_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/ops"
)

const (
	backupInterval  = 20 * time.Millisecond
	backupEarlyWait = 5 * time.Millisecond
	backupSettle    = 3 * backupInterval
	backupDeadline  = 2 * time.Second
)

func TestNewBackupRunnerRejectsInvalidArguments(t *testing.T) {
	snapshot := func(context.Context) error { return nil }

	if _, err := ops.NewBackupRunner(0, snapshot, newTestLogger(t)); err == nil {
		t.Fatal("zero interval accepted")
	}

	if _, err := ops.NewBackupRunner(-time.Second, snapshot, newTestLogger(t)); err == nil {
		t.Fatal("negative interval accepted")
	}

	if _, err := ops.NewBackupRunner(time.Minute, nil, newTestLogger(t)); err == nil {
		t.Fatal("nil snapshot accepted")
	}
}

func TestBackupRunnerTakesSnapshotAfterInterval(t *testing.T) {
	var calls atomic.Int64

	runner := newBackupRunner(t, func(context.Context) error {
		calls.Add(1)
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- runner.Run(ctx)
	}()

	time.Sleep(backupEarlyWait)

	if got := calls.Load(); got != 0 {
		t.Fatalf("snapshots before the interval: %d", got)
	}

	waitFor(t, func() bool { return calls.Load() >= 1 })

	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestBackupRunnerTakesSnapshotOnEachTick(t *testing.T) {
	var calls atomic.Int64

	runner := newBackupRunner(t, func(context.Context) error {
		calls.Add(1)
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- runner.Run(ctx)
	}()

	waitFor(t, func() bool { return calls.Load() >= 3 })

	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}

	settled := calls.Load()
	time.Sleep(backupSettle)

	if got := calls.Load(); got != settled {
		t.Fatalf("snapshots after Run returned: %d, want %d", got, settled)
	}
}

func TestBackupRunnerContinuesAfterSnapshotError(t *testing.T) {
	var calls atomic.Int64

	runner := newBackupRunner(t, func(context.Context) error {
		if calls.Add(1) == 1 {
			return errors.New("snapshot failed")
		}

		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- runner.Run(ctx)
	}()

	waitFor(t, func() bool { return calls.Load() >= 3 })

	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestBackupRunnerStopsOnCancelledContext(t *testing.T) {
	var calls atomic.Int64

	runner := newBackupRunner(t, func(context.Context) error {
		calls.Add(1)
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if got := calls.Load(); got != 0 {
		t.Fatalf("snapshots taken after cancellation: %d", got)
	}
}

func newBackupRunner(t *testing.T, snapshot ops.SnapshotFunc) *ops.BackupRunner {
	t.Helper()

	runner, err := ops.NewBackupRunner(backupInterval, snapshot, newTestLogger(t))
	if err != nil {
		t.Fatalf("NewBackupRunner: %v", err)
	}

	return runner
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(backupDeadline)

	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("condition not met within the deadline")
}
