package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

const (
	testChatID       int64 = 1001
	otherChatID      int64 = 1002
	testLead               = 15
	testTimezone           = "Europe/Moscow"
	testDayPattern         = "every_day"
	statusActive           = "active"
	statusOK               = "ok"
	statusPending          = "pending"
	seedClockMorning       = "09:00"
	seedClockEvening       = "21:00"
	seedDate               = "2026-12-10"
	poolWait               = 50 * time.Millisecond
)

func TestOpenCreatesDatabaseAndSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "bot.db")
	store := openAt(t, path)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file: %v", err)
	}
	if mode := pragma(t, store, "journal_mode"); mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	if fk := pragma(t, store, "foreign_keys"); fk != "1" {
		t.Fatalf("foreign_keys = %q, want 1", fk)
	}
	requireTables(t, store)
}

func TestOpenReopenAppliesMigrationsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bot.db")
	first := openAt(t, path)
	version := gooseVersion(t, first)
	if version != 1 {
		t.Fatalf("goose version = %d, want 1", version)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first store: %v", err)
	}

	second := openAt(t, path)
	if got := gooseVersion(t, second); got != version {
		t.Fatalf("goose version after reopen = %d, want %d", got, version)
	}
	applied := countRows(t, second,
		"SELECT COUNT(*) FROM goose_db_version WHERE version_id = ? AND is_applied = 1", version)
	if applied != 1 {
		t.Fatalf("applied rows for version %d = %d, want 1", version, applied)
	}
	requireTables(t, second)
}

func TestOpenAcceptsRelativeAndUnusualPaths(t *testing.T) {
	t.Run("relative", func(t *testing.T) {
		t.Chdir(t.TempDir())
		store := openAt(t, filepath.Join("data", "bot.db"))
		if err := store.Ping(context.Background()); err != nil {
			t.Fatalf("ping relative store: %v", err)
		}
	})
	t.Run("space", func(t *testing.T) {
		store := openAt(t, filepath.Join(t.TempDir(), "with space", "bot db.db"))
		requireTables(t, store)
	})
	t.Run("container path", func(t *testing.T) {
		store := openAt(t, filepath.Join(t.TempDir(), "data", "tabiletki_bot.db"))
		requireTables(t, store)
	})
}

func TestMigrationDownAndUpRebuildsSchema(t *testing.T) {
	store := newTestStore(t)
	provider := migrationProvider(t, store)
	if _, err := provider.Down(context.Background()); err != nil {
		t.Fatalf("down migrations: %v", err)
	}
	for _, name := range schemaTables() {
		if tableExists(t, store, name) {
			t.Fatalf("table %q survived the down migration", name)
		}
	}
	if _, err := provider.Up(context.Background()); err != nil {
		t.Fatalf("up migrations: %v", err)
	}
	requireTables(t, store)
}

func TestPingUntilClose(t *testing.T) {
	store := newTestStore(t)
	if err := store.Ping(context.Background()); err != nil {
		t.Fatalf("ping open store: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	if err := store.Ping(context.Background()); err == nil {
		t.Fatal("ping after close succeeded")
	}
}

func TestSeedUserInsertsRow(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	if got := countRows(t, store, "SELECT COUNT(*) FROM users WHERE chat_id = ?", testChatID); got != 1 {
		t.Fatalf("users = %d, want 1", got)
	}
	var timezone, delivery string
	var lead int
	row := store.db.QueryRowContext(context.Background(),
		"SELECT timezone, default_lead_minutes, delivery_status FROM users WHERE chat_id = ?", testChatID)
	if err := row.Scan(&timezone, &lead, &delivery); err != nil {
		t.Fatalf("scan user: %v", err)
	}
	if timezone != testTimezone || lead != testLead || delivery != statusOK {
		t.Fatalf("user = %q/%d/%q", timezone, lead, delivery)
	}
}

func TestSeedMedicationInsertsRowAndTimes(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning, seedClockEvening)
	if medID <= 0 {
		t.Fatalf("medication id = %d, want positive", medID)
	}

	if got := countRows(t, store, "SELECT COUNT(*) FROM medications WHERE id = ?", medID); got != 1 {
		t.Fatalf("medications = %d, want 1", got)
	}
	var name, pattern, status, leads string
	var startDate, endDate *string
	row := store.db.QueryRowContext(context.Background(),
		"SELECT name, day_pattern, status, custom_leads, start_date, end_date FROM medications WHERE id = ?", medID)
	if err := row.Scan(&name, &pattern, &status, &leads, &startDate, &endDate); err != nil {
		t.Fatalf("scan medication: %v", err)
	}
	if want := fmt.Sprintf("Med %d", medID); name != want {
		t.Fatalf("medication name = %q, want %q", name, want)
	}
	if pattern != testDayPattern || status != statusActive || leads != "[]" {
		t.Fatalf("medication = %q/%q/%q", pattern, status, leads)
	}
	if startDate != nil || endDate != nil {
		t.Fatalf("medication dates = %v/%v, want nil", startDate, endDate)
	}

	if got := countRows(t, store,
		"SELECT COUNT(*) FROM medication_times WHERE medication_id = ?", medID); got != 2 {
		t.Fatalf("medication_times = %d, want 2", got)
	}
	rows, err := store.db.QueryContext(context.Background(),
		"SELECT position, clock FROM medication_times WHERE medication_id = ? ORDER BY position", medID)
	if err != nil {
		t.Fatalf("query medication times: %v", err)
	}
	defer rows.Close()
	var clocks []string
	for rows.Next() {
		var position int
		var clock string
		if err := rows.Scan(&position, &clock); err != nil {
			t.Fatalf("scan medication time: %v", err)
		}
		if position != len(clocks) {
			t.Fatalf("position = %d, want %d", position, len(clocks))
		}
		clocks = append(clocks, clock)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("medication time rows: %v", err)
	}
	if len(clocks) != 2 || clocks[0] != seedClockMorning || clocks[1] != seedClockEvening {
		t.Fatalf("clocks = %v", clocks)
	}
}

func TestSeedIntakeInsertsRow(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	medID := seedMedication(t, store, testChatID, seedClockMorning)
	intakeID := seedIntake(t, store, medID, testChatID, seedDate, seedClockMorning)
	if intakeID <= 0 {
		t.Fatalf("intake id = %d, want positive", intakeID)
	}

	if got := countRows(t, store, "SELECT COUNT(*) FROM intakes WHERE id = ?", intakeID); got != 1 {
		t.Fatalf("intakes = %d, want 1", got)
	}
	var localDate, clock, scheduledAt, intakeStatus string
	row := store.db.QueryRowContext(context.Background(),
		"SELECT local_date, clock, scheduled_at, status FROM intakes WHERE id = ?", intakeID)
	if err := row.Scan(&localDate, &clock, &scheduledAt, &intakeStatus); err != nil {
		t.Fatalf("scan intake: %v", err)
	}
	if localDate != seedDate || clock != seedClockMorning || intakeStatus != statusPending {
		t.Fatalf("intake = %q/%q/%q", localDate, clock, intakeStatus)
	}
	if scheduledAt != "2026-12-10T09:00:00Z" {
		t.Fatalf("scheduled_at = %q", scheduledAt)
	}
}

func TestTimeFormatRoundTrip(t *testing.T) {
	at, err := time.Parse(time.RFC3339, "2026-12-11T02:59:59+03:00")
	if err != nil {
		t.Fatalf("parse sample time: %v", err)
	}
	if got := fmtTime(at); got != "2026-12-10T23:59:59Z" {
		t.Fatalf("fmtTime = %q, want %q", got, "2026-12-10T23:59:59Z")
	}
	parsed, err := parseTime("2026-12-10T23:59:59Z")
	if err != nil {
		t.Fatalf("parseTime: %v", err)
	}
	if !parsed.Equal(at) {
		t.Fatalf("parseTime = %s, want %s", parsed, at)
	}
	if _, err := parseTime("2026-12-10 23:59:59"); err == nil {
		t.Fatal("parseTime accepted a non-canonical layout")
	}
}

func TestTransactionHoldsTheSingleConnection(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	first := "2026-12-10T09:00:00Z"
	second := "2026-12-10T09:01:00Z"
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO scheduler_state (id, last_tick_at) VALUES (1, ?)", first); err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert in transaction: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE scheduler_state SET last_tick_at = ? WHERE id = 1", second); err != nil {
		_ = tx.Rollback()
		t.Fatalf("update in transaction: %v", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, poolWait)
	defer cancel()
	if err := store.db.PingContext(waitCtx); err == nil {
		_ = tx.Rollback()
		t.Fatal("pool query succeeded while the transaction held the only connection")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		_ = tx.Rollback()
		t.Fatalf("pool query error = %v, want context deadline exceeded", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit transaction: %v", err)
	}
	var stored string
	row := store.db.QueryRowContext(ctx, "SELECT last_tick_at FROM scheduler_state WHERE id = 1")
	if err := row.Scan(&stored); err != nil {
		t.Fatalf("scan scheduler state: %v", err)
	}
	if stored != second {
		t.Fatalf("last_tick_at = %q, want %q", stored, second)
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return openAt(t, filepath.Join(t.TempDir(), "test.db"))
}

func openAt(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open %q: %v", path, err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close %q: %v", path, err)
		}
	})
	return store
}

func seedUser(t *testing.T, s *Store, chatID int64) {
	t.Helper()
	now := fmtTime(time.Now())
	execSeed(t, s,
		"INSERT INTO users (chat_id, timezone, default_lead_minutes, delivery_status, created_at, updated_at) "+
			"VALUES (?, ?, ?, ?, ?, ?)",
		chatID, testTimezone, testLead, statusOK, now, now)
}

func seedMedication(t *testing.T, s *Store, chatID int64, clocks ...string) int64 {
	t.Helper()
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin seed medication: %v", err)
	}
	now := fmtTime(time.Now())
	result, err := tx.ExecContext(ctx,
		"INSERT INTO medications (chat_id, name, day_pattern, status, created_at, updated_at) "+
			"VALUES (?, '', ?, ?, ?, ?)",
		chatID, testDayPattern, statusActive, now, now)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert medication: %v", err)
	}
	medID, err := result.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("medication id: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE medications SET name = ? WHERE id = ?", fmt.Sprintf("Med %d", medID), medID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("name medication: %v", err)
	}
	for position, clock := range clocks {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO medication_times (medication_id, position, clock) VALUES (?, ?, ?)",
			medID, position, clock); err != nil {
			_ = tx.Rollback()
			t.Fatalf("insert medication time %q: %v", clock, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed medication: %v", err)
	}
	return medID
}

func seedIntake(t *testing.T, s *Store, medID, chatID int64, date, clock string) int64 {
	t.Helper()
	scheduled, err := time.Parse("2006-01-02 15:04", date+" "+clock)
	if err != nil {
		t.Fatalf("parse intake time %q %q: %v", date, clock, err)
	}
	now := fmtTime(time.Now())
	result, err := s.db.ExecContext(context.Background(),
		"INSERT INTO intakes (chat_id, medication_id, local_date, clock, scheduled_at, status, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)",
		chatID, medID, date, clock, fmtTime(scheduled), statusPending, now)
	if err != nil {
		t.Fatalf("insert intake: %v", err)
	}
	intakeID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("intake id: %v", err)
	}
	return intakeID
}

func execSeed(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if _, err := s.db.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("seed %q: %v", query, err)
	}
}

func schemaTables() []string {
	return []string{
		"users",
		"medications",
		"medication_times",
		"intakes",
		"reminder_messages",
		"reminders",
		"reminder_message_items",
		"dialog_states",
		"scheduler_state",
	}
}

func requireTables(t *testing.T, s *Store) {
	t.Helper()
	present := map[string]bool{}
	rows, err := s.db.QueryContext(context.Background(),
		"SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		present[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("table rows: %v", err)
	}
	for _, name := range schemaTables() {
		if !present[name] {
			t.Errorf("table %q is missing", name)
		}
	}
}

func tableExists(t *testing.T, s *Store, name string) bool {
	t.Helper()
	return countRows(t, s,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name) > 0
}

func countRows(t *testing.T, s *Store, query string, args ...any) int {
	t.Helper()
	var count int
	row := s.db.QueryRowContext(context.Background(), query, args...)
	if err := row.Scan(&count); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return count
}

func pragma(t *testing.T, s *Store, name string) string {
	t.Helper()
	var value string
	row := s.db.QueryRowContext(context.Background(), "PRAGMA "+name)
	if err := row.Scan(&value); err != nil {
		t.Fatalf("pragma %s: %v", name, err)
	}
	return value
}

func gooseVersion(t *testing.T, s *Store) int64 {
	t.Helper()
	var version int64
	row := s.db.QueryRowContext(context.Background(), "SELECT MAX(version_id) FROM goose_db_version")
	if err := row.Scan(&version); err != nil {
		t.Fatalf("goose version: %v", err)
	}
	return version
}

func migrationProvider(t *testing.T, s *Store) *goose.Provider {
	t.Helper()
	dir, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, s.db, dir)
	if err != nil {
		t.Fatalf("create migration provider: %v", err)
	}
	return provider
}

func TestForeignKeysAreEnforced(t *testing.T) {
	store := newTestStore(t)
	_, err := store.db.ExecContext(context.Background(),
		"INSERT INTO medications (chat_id, name, day_pattern, status, created_at, updated_at) "+
			"VALUES (?, 'Ghost', ?, ?, ?, ?)",
		otherChatID, testDayPattern, statusActive, "2026-12-10T09:00:00Z", "2026-12-10T09:00:00Z")
	if err == nil {
		t.Fatal("inserting a medication for a missing user succeeded")
	}
}
