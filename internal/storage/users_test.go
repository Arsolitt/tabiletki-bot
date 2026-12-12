package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const staleWriteHold = 200 * time.Millisecond

func TestTouchUserCreatesOnboardingUser(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	user, err := store.TouchUser(ctx, testChatID, now)
	if err != nil {
		t.Fatalf("touch user: %v", err)
	}

	if user.ChatID != testChatID {
		t.Fatalf("chat id = %d, want %d", user.ChatID, testChatID)
	}

	if user.Timezone != DefaultTimezone {
		t.Fatalf("timezone = %q, want %q", user.Timezone, DefaultTimezone)
	}

	if user.DefaultLeadMinutes != domain.DefaultLeadMinutes {
		t.Fatalf("default lead = %d, want %d", user.DefaultLeadMinutes, domain.DefaultLeadMinutes)
	}

	if user.DeliveryStatus != domain.DeliveryOK {
		t.Fatalf("delivery status = %q, want %q", user.DeliveryStatus, domain.DeliveryOK)
	}

	if !user.CreatedAt.Equal(now) || !user.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps = %v / %v, want %v", user.CreatedAt, user.UpdatedAt, now)
	}

	if state := usrDialogState(t, store, testChatID); state != string(domain.DialogOnboardTZ) {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogOnboardTZ)
	}

	again, err := store.TouchUser(ctx, testChatID, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("touch existing user: %v", err)
	}

	if !again.CreatedAt.Equal(user.CreatedAt) || !again.UpdatedAt.Equal(user.UpdatedAt) {
		t.Fatalf("existing user timestamps changed: %v", again)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM users"); rows != 1 {
		t.Fatalf("users = %d, want 1", rows)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM dialog_states"); rows != 1 {
		t.Fatalf("dialogs = %d, want 1", rows)
	}

	stored, err := store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if stored.ChatID != user.ChatID || stored.Timezone != user.Timezone ||
		stored.DefaultLeadMinutes != user.DefaultLeadMinutes || stored.DeliveryStatus != user.DeliveryStatus {
		t.Fatalf("stored user = %v, want %v", stored, user)
	}

	if _, err := store.GetUser(ctx, otherChatID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown user error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestListUsersOrdersByChatID(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, otherChatID)
	seedUser(t, store, testChatID)

	users, err := store.ListUsers(context.Background())
	if err != nil {
		t.Fatalf("list users: %v", err)
	}

	if len(users) != 2 {
		t.Fatalf("users = %d, want 2", len(users))
	}

	if users[0].ChatID != testChatID || users[1].ChatID != otherChatID {
		t.Fatalf("chat order = %d, %d, want %d, %d",
			users[0].ChatID, users[1].ChatID, testChatID, otherChatID)
	}
}

func TestUpdateUserSettingsPersistsAndValidates(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	changed := now.Add(time.Hour)

	if err := store.UpdateUserSettings(ctx, testChatID, "Asia/Tokyo", 30, changed); err != nil {
		t.Fatalf("update user settings: %v", err)
	}

	user, err := store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if user.Timezone != "Asia/Tokyo" || user.DefaultLeadMinutes != 30 {
		t.Fatalf("settings = %q / %d, want Asia/Tokyo / 30", user.Timezone, user.DefaultLeadMinutes)
	}

	if !user.UpdatedAt.Equal(changed) {
		t.Fatalf("updated_at = %v, want %v", user.UpdatedAt, changed)
	}

	if err := store.UpdateUserSettings(ctx, testChatID, "", 30, changed); err == nil {
		t.Fatal("empty timezone was accepted")
	}

	if err := store.UpdateUserSettings(ctx, testChatID, "Asia/Tokyo", domain.MaxLeadMinutes+1, changed); !errors.Is(
		err, domain.ErrLeadRange,
	) {
		t.Fatalf("lead out of range error = %v, want %v", err, domain.ErrLeadRange)
	}

	if err := store.UpdateUserSettings(ctx, otherChatID, "Asia/Tokyo", 15, changed); !errors.Is(
		err, domain.ErrNotFound,
	) {
		t.Fatalf("unknown chat error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestSetUserDeliveryStatusTransitions(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	first := now.Add(time.Hour)

	if err := store.SetUserDeliveryStatus(ctx, testChatID, domain.DeliveryOK, first); err != nil {
		t.Fatalf("set same delivery status: %v", err)
	}

	user, err := store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if !user.UpdatedAt.Equal(now) {
		t.Fatalf("same status changed updated_at to %v, want %v", user.UpdatedAt, now)
	}

	blocked := first.Add(time.Hour)

	if err := store.SetUserDeliveryStatus(ctx, testChatID, domain.DeliveryBlocked, blocked); err != nil {
		t.Fatalf("block delivery: %v", err)
	}

	user, err = store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if user.DeliveryStatus != domain.DeliveryBlocked || !user.UpdatedAt.Equal(blocked) {
		t.Fatalf("blocked user = %v, want status %q at %v", user, domain.DeliveryBlocked, blocked)
	}

	if err := store.SetUserDeliveryStatus(ctx, testChatID, domain.DeliveryBlocked, blocked.Add(time.Hour)); err != nil {
		t.Fatalf("set same blocked status: %v", err)
	}

	user, err = store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if !user.UpdatedAt.Equal(blocked) {
		t.Fatalf("same blocked status changed updated_at to %v, want %v", user.UpdatedAt, blocked)
	}

	if err := store.SetUserDeliveryStatus(ctx, testChatID, domain.DeliveryOK, blocked.Add(time.Hour)); err != nil {
		t.Fatalf("unblock delivery: %v", err)
	}

	user, err = store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if user.DeliveryStatus != domain.DeliveryOK {
		t.Fatalf("delivery status = %q, want %q", user.DeliveryStatus, domain.DeliveryOK)
	}

	invalid := domain.UserDeliveryStatus("gone")

	if err := store.SetUserDeliveryStatus(ctx, testChatID, invalid, blocked.Add(time.Hour)); !errors.Is(
		err, domain.ErrInvalidTransition,
	) {
		t.Fatalf("invalid transition error = %v, want %v", err, domain.ErrInvalidTransition)
	}

	if err := store.SetUserDeliveryStatus(ctx, otherChatID, domain.DeliveryBlocked, blocked); !errors.Is(
		err, domain.ErrNotFound,
	) {
		t.Fatalf("unknown chat error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestTouchUserDoesNotReopenFinishedOnboarding(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	if err := store.DeleteDialog(ctx, testChatID); err != nil {
		t.Fatalf("delete dialog: %v", err)
	}

	again, err := store.TouchUser(ctx, testChatID, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("touch existing user: %v", err)
	}

	if rows := countRows(t, store, "SELECT COUNT(*) FROM dialog_states WHERE chat_id = ?", testChatID); rows != 0 {
		t.Fatalf("dialog rows = %d, want 0", rows)
	}

	if !again.UpdatedAt.Equal(now) {
		t.Fatalf("updated at = %v, want %v", again.UpdatedAt, now)
	}
}

func TestSetUserDeliveryStatusRejectsStaleRow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bot.db")
	store := openAt(t, path)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	lock := staleWriteTx(t, path,
		"UPDATE users SET delivery_status = ? WHERE chat_id = ?",
		string(domain.DeliveryBlocked), testChatID)

	done := make(chan struct{})
	var gotErr error

	go func() {
		defer close(done)
		gotErr = store.SetUserDeliveryStatus(ctx, testChatID, domain.DeliveryBlocked, now.Add(time.Hour))
	}()

	time.Sleep(staleWriteHold)

	if err := lock.Commit(); err != nil {
		t.Fatalf("commit concurrent delivery status: %v", err)
	}

	<-done

	if gotErr == nil {
		t.Fatal("delivery status update on a stale row succeeded")
	}

	user, err := store.GetUser(ctx, testChatID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	if user.DeliveryStatus != domain.DeliveryBlocked {
		t.Fatalf("delivery status = %q, want %q", user.DeliveryStatus, domain.DeliveryBlocked)
	}
}

func staleWriteTx(t *testing.T, path, query string, args ...any) *sql.Tx {
	t.Helper()

	db, err := sql.Open("sqlite", "file:"+path+dsnOptions)
	if err != nil {
		t.Fatalf("open concurrent connection: %v", err)
	}
	db.SetMaxOpenConns(1)

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close concurrent connection: %v", err)
		}
	})

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin concurrent transaction: %v", err)
	}

	t.Cleanup(func() {
		_ = tx.Rollback()
	})

	if _, err := tx.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("hold concurrent write: %v", err)
	}

	return tx
}

func TestDeleteUserDataRemovesEverything(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	if _, err := store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	medID := seedMedication(t, store, testChatID, seedClockMorning)
	seedIntake(t, store, medID, testChatID, seedDate, seedClockMorning)

	if err := store.DeleteUserData(ctx, testChatID); err != nil {
		t.Fatalf("delete user data: %v", err)
	}

	for _, table := range []string{"users", "medications", "medication_times", "intakes", "dialog_states"} {
		if rows := countRows(t, store, "SELECT COUNT(*) FROM "+table); rows != 0 {
			t.Fatalf("%s = %d rows after delete, want 0", table, rows)
		}
	}

	if err := store.DeleteUserData(ctx, testChatID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete error = %v, want %v", err, domain.ErrNotFound)
	}
}

func usrDialogState(t *testing.T, s *Store, chatID int64) string {
	t.Helper()

	var state string

	row := s.db.QueryRowContext(context.Background(), "SELECT state FROM dialog_states WHERE chat_id = ?", chatID)
	if err := row.Scan(&state); err != nil {
		t.Fatalf("read dialog state: %v", err)
	}

	return state
}
