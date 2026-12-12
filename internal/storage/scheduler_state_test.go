package storage

import (
	"context"
	"testing"
	"time"
)

func TestLastTickAtIsZeroBeforeFirstTick(t *testing.T) {
	store := newTestStore(t)

	got, err := store.LastTickAt(context.Background())
	if err != nil {
		t.Fatalf("last tick: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("last tick = %v, want zero time", got)
	}
}

func TestSaveLastTickReplacesTheSingleRow(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	first := time.Date(2026, 12, 12, 7, 30, 15, 0, time.UTC)

	if err := store.SaveLastTick(ctx, first); err != nil {
		t.Fatalf("save first tick: %v", err)
	}
	got, err := store.LastTickAt(ctx)
	if err != nil {
		t.Fatalf("last tick after first save: %v", err)
	}
	if !got.Equal(first) {
		t.Fatalf("last tick = %v, want %v", got, first)
	}

	second := first.Add(time.Minute).Add(500 * time.Millisecond)
	if err := store.SaveLastTick(ctx, second); err != nil {
		t.Fatalf("save second tick: %v", err)
	}
	got, err = store.LastTickAt(ctx)
	if err != nil {
		t.Fatalf("last tick after second save: %v", err)
	}
	if want := second.Truncate(time.Second); !got.Equal(want) {
		t.Fatalf("last tick = %v, want %v", got, want)
	}
	if rows := countRows(t, store, "SELECT COUNT(*) FROM scheduler_state"); rows != 1 {
		t.Fatalf("scheduler_state rows = %d, want 1", rows)
	}
}
