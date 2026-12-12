package storage

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const (
	snapRounds  = 5
	snapKeep    = 2
	snapRetain  = 3
	privateMode = 0o600
)

func TestSnapshotCreatesUsableCopy(t *testing.T) {
	dir := t.TempDir()
	store := openAt(t, filepath.Join(dir, "bot.db"))
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	seedIntake(t, store, medID, testChatID, seedDate, seedClockMorning)

	dest := filepath.Join(dir, "snapshots")
	snapPath, err := store.Snapshot(context.Background(), dest, snapRetain)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if dir := filepath.Dir(snapPath); dir != dest {
		t.Fatalf("snapshot dir = %q, want %q", dir, dest)
	}
	name := filepath.Base(snapPath)
	if !strings.HasPrefix(name, "tabiletki-bot-") || !strings.HasSuffix(name, ".db") {
		t.Fatalf("snapshot name = %q, want tabiletki-bot-*.db", name)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}

	snapshot, err := Open(context.Background(), snapPath)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	t.Cleanup(func() {
		if err := snapshot.Close(); err != nil {
			t.Errorf("close snapshot: %v", err)
		}
	})
	if rows := countRows(t, snapshot, "SELECT COUNT(*) FROM users"); rows != 1 {
		t.Fatalf("snapshot users = %d, want 1", rows)
	}
	if rows := countRows(t, snapshot, "SELECT COUNT(*) FROM intakes"); rows != 1 {
		t.Fatalf("snapshot intakes = %d, want 1", rows)
	}
}

func TestDatabaseAndSnapshotFilesArePrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bot.db")

	withUmask(t, 0, func() {
		store := openAt(t, path)

		if mode := fileMode(t, path); mode != privateMode {
			t.Fatalf("database mode = %o, want %o", mode, privateMode)
		}

		snapPath, err := store.Snapshot(context.Background(), filepath.Join(dir, "snapshots"), snapRetain)
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}

		if mode := fileMode(t, snapPath); mode != privateMode {
			t.Fatalf("snapshot mode = %o, want %o", mode, privateMode)
		}
	})
}

func withUmask(t *testing.T, mask int, run func()) {
	t.Helper()

	previous := syscall.Umask(mask)
	defer syscall.Umask(previous)

	run()
}

func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}

	return info.Mode().Perm()
}

func TestSnapshotCreatesMissingDestination(t *testing.T) {
	dir := t.TempDir()
	store := newTestStore(t)
	dest := filepath.Join(dir, "nested", "snapshots")

	snapPath, err := store.Snapshot(context.Background(), dest, snapRetain)
	if err != nil {
		t.Fatalf("snapshot into missing destination: %v", err)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}
}

func TestSnapshotRejectsRetentionBelowOne(t *testing.T) {
	store := newTestStore(t)
	dir := t.TempDir()

	if _, err := store.Snapshot(context.Background(), dir, 0); err == nil {
		t.Fatal("snapshot with zero retention succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read destination: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("destination entries = %d, want 0", len(entries))
	}
}

func TestSnapshotKeepsNewestFiles(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "snapshots")
	store := newTestStore(t)
	ctx := context.Background()
	created := make([]string, 0, snapRounds)

	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatalf("create snapshot destination: %v", err)
	}
	unrelated := filepath.Join(dest, "notes.txt")
	if err := os.WriteFile(unrelated, []byte("keep me"), 0o600); err != nil {
		t.Fatalf("write unrelated file: %v", err)
	}

	for range snapRounds {
		snapPath, err := store.Snapshot(ctx, dest, snapKeep)
		if err != nil {
			t.Fatalf("snapshot %d: %v", len(created), err)
		}
		created = append(created, filepath.Base(snapPath))
	}
	slices.Sort(created)

	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatalf("read snapshots: %v", err)
	}
	remaining := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "tabiletki-bot-") {
			remaining = append(remaining, entry.Name())
		}
	}
	if !slices.Equal(remaining, created[len(created)-snapKeep:]) {
		t.Fatalf("remaining snapshots = %v, want newest %v", remaining, created[len(created)-snapKeep:])
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file removed by pruning: %v", err)
	}
}
