package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestGetDialogReturnsIdleWhenAbsent(t *testing.T) {
	store := newTestStore(t)

	dialog, err := store.GetDialog(context.Background(), testChatID)
	if err != nil {
		t.Fatalf("get dialog: %v", err)
	}
	if dialog.State != domain.DialogIdle {
		t.Fatalf("state = %q, want %q", dialog.State, domain.DialogIdle)
	}
	if dialog.ChatID != testChatID {
		t.Fatalf("chat id = %d, want %d", dialog.ChatID, testChatID)
	}
	if !dialog.UpdatedAt.IsZero() || dialog.Payload != "" {
		t.Fatalf("dialog = %+v, want empty payload and zero time", dialog)
	}
}

func TestSaveDialogUpsertsPayloadAndRejectsInvalidTransition(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	ctx := context.Background()
	first := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedName, Payload: "name"}, first); err != nil {
		t.Fatalf("save med_name: %v", err)
	}
	second := first.Add(time.Minute)
	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedNote, Payload: "note"}, second); err != nil {
		t.Fatalf("save med_note: %v", err)
	}
	third := second.Add(time.Minute)
	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedNote, Payload: "note updated"}, third); err != nil {
		t.Fatalf("resave med_note: %v", err)
	}

	dialog, err := store.GetDialog(ctx, testChatID)
	if err != nil {
		t.Fatalf("get dialog: %v", err)
	}
	if dialog.State != domain.DialogMedNote {
		t.Fatalf("state = %q, want %q", dialog.State, domain.DialogMedNote)
	}
	if dialog.Payload != "note updated" {
		t.Fatalf("payload = %q, want %q", dialog.Payload, "note updated")
	}
	if !dialog.UpdatedAt.Equal(third) {
		t.Fatalf("updated at = %v, want %v", dialog.UpdatedAt, third)
	}

	err = store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedSummary}, third.Add(time.Minute))
	if !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("med_note to med_summary error = %v, want %v", err, domain.ErrInvalidTransition)
	}

	dialog, err = store.GetDialog(ctx, testChatID)
	if err != nil {
		t.Fatalf("get dialog after rejected save: %v", err)
	}
	if dialog.State != domain.DialogMedNote || dialog.Payload != "note updated" {
		t.Fatalf("dialog after rejected save = %+v, want med_note with updated payload", dialog)
	}
}

func TestSaveDialogFromIdleAllowsEntryStates(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	for _, state := range []domain.DialogState{domain.DialogOnboardTZ, domain.DialogSettingsLead} {
		if err := store.SaveDialog(ctx, domain.Dialog{ChatID: testChatID, State: state}, now); err != nil {
			t.Fatalf("save %q from idle: %v", state, err)
		}
		if err := store.DeleteDialog(ctx, testChatID); err != nil {
			t.Fatalf("delete dialog after %q: %v", state, err)
		}
	}
}

func TestDialogSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dialog.db")
	ctx := context.Background()
	saved := time.Date(2026, 12, 12, 10, 15, 0, 0, time.UTC)

	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	seedUser(t, store, testChatID)
	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedName, Payload: "saved"}, saved); err != nil {
		t.Fatalf("save dialog: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Errorf("close reopened store: %v", err)
		}
	})

	dialog, err := reopened.GetDialog(ctx, testChatID)
	if err != nil {
		t.Fatalf("get dialog after reopen: %v", err)
	}
	if dialog.State != domain.DialogMedName || dialog.Payload != "saved" || !dialog.UpdatedAt.Equal(saved) {
		t.Fatalf("dialog after reopen = %+v, want med_name/saved/%v", dialog, saved)
	}
}

func TestDeleteDialogReturnsToIdleAndToleratesMissingRow(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	ctx := context.Background()

	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedName, Payload: "name"}, time.Now()); err != nil {
		t.Fatalf("save dialog: %v", err)
	}
	if err := store.DeleteDialog(ctx, testChatID); err != nil {
		t.Fatalf("delete dialog: %v", err)
	}

	dialog, err := store.GetDialog(ctx, testChatID)
	if err != nil {
		t.Fatalf("get dialog after delete: %v", err)
	}
	if dialog.State != domain.DialogIdle || dialog.Payload != "" {
		t.Fatalf("dialog after delete = %+v, want idle", dialog)
	}

	if err := store.DeleteDialog(ctx, testChatID); err != nil {
		t.Fatalf("delete missing dialog: %v", err)
	}
}

func TestDialogsAreIsolatedPerChat(t *testing.T) {
	store := newTestStore(t)
	seedUser(t, store, testChatID)
	seedUser(t, store, otherChatID)
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: testChatID, State: domain.DialogMedName, Payload: "first"}, now); err != nil {
		t.Fatalf("save dialog for first chat: %v", err)
	}
	if err := store.SaveDialog(ctx,
		domain.Dialog{ChatID: otherChatID, State: domain.DialogSettingsLead, Payload: "second"}, now); err != nil {
		t.Fatalf("save dialog for second chat: %v", err)
	}
	if err := store.DeleteDialog(ctx, testChatID); err != nil {
		t.Fatalf("delete dialog for first chat: %v", err)
	}

	dialog, err := store.GetDialog(ctx, testChatID)
	if err != nil {
		t.Fatalf("get dialog for first chat: %v", err)
	}
	if dialog.State != domain.DialogIdle {
		t.Fatalf("first chat state = %q, want %q", dialog.State, domain.DialogIdle)
	}

	dialog, err = store.GetDialog(ctx, otherChatID)
	if err != nil {
		t.Fatalf("get dialog for second chat: %v", err)
	}
	if dialog.State != domain.DialogSettingsLead || dialog.Payload != "second" {
		t.Fatalf("second chat dialog = %+v, want settings_lead with payload", dialog)
	}
}
