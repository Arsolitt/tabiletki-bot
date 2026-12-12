package bot

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

func mwDueReminders(t *testing.T, tb *testBot) int {
	t.Helper()

	due, err := tb.Store.ListDueReminders(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("list due reminders: %v", err)
	}

	return len(due)
}

func mwReminderRedrawn(t *testing.T, tb *testBot) bool {
	t.Helper()

	for _, edit := range tb.Edits() {
		if edit.MessageID == mwReminderMsgID && edit.Text == messages.ReminderRU().Empty {
			return true
		}
	}

	return false
}

func mwMedicationCount(t *testing.T, tb *testBot, chatID int64) int {
	t.Helper()

	count, err := tb.Store.CountMedications(context.Background(), chatID)
	if err != nil {
		t.Fatalf("count medications of %d: %v", chatID, err)
	}

	return count
}

func mwPointDraftAtOtherChat(t *testing.T, tb *testBot) {
	t.Helper()

	ctx := context.Background()

	dialog, err := tb.Store.GetDialog(ctx, tb.ChatID)
	if err != nil {
		t.Fatalf("load dialog: %v", err)
	}

	draft, err := tb.mwDraft(dialog)
	if err != nil {
		t.Fatalf("decode draft: %v", err)
	}

	draft.Med.ChatID = mwChatOther

	if err := tb.mwSaveDraft(ctx, tb.ChatID, domain.DialogMedSummary, draft); err != nil {
		t.Fatalf("save draft: %v", err)
	}
}

func TestMedWizardEditReplacesFutureSchedule(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	med := tb.SeedMed(domain.Medication{
		Name:       mwMedName,
		DayPattern: domain.DayPatternEveryDay,
		Times: []domain.MedicationTime{
			{Clock: mwClock(t, mwMorningClock), Dose: mwMorningDose},
		},
	})
	intake := mwSeedSchedule(t, tb, med)

	if got := mwDueReminders(t, tb); got != mwReminderLeadID {
		t.Fatalf("due reminders before the edit = %d, want %d", got, mwReminderLeadID)
	}

	mwTap(t, tb, messages.CBMedCard(med.ID))
	mwTap(t, tb, messages.CBMedEdit(med.ID))
	mwTap(t, tb, messages.CBWizardKeep())
	mwTap(t, tb, messages.CBWizardSkip())
	mwTap(t, tb, messages.CBWizardTimeRemove(0))
	mwSend(t, tb, mwNoonClock+" "+mwEveningDose)
	mwTap(t, tb, messages.CBWizardTimesDone())
	mwTap(t, tb, messages.CBWizardDaysDone())
	mwTap(t, tb, messages.CBWizardSkip())
	mwTap(t, tb, messages.CBWizardSkip())
	mwTap(t, tb, messages.CBWizardLeadDefault())
	mwTap(t, tb, messages.CBWizardSave())

	if _, err := tb.Store.GetIntake(context.Background(), intake.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("future intake still exists: %v", err)
	}

	if got := mwDueReminders(t, tb); got != 0 {
		t.Fatalf("due reminders after the edit = %d, want 0", got)
	}

	if !mwReminderRedrawn(t, tb) {
		t.Fatalf("reminder message %d was not redrawn: %v", mwReminderMsgID, tb.Edits())
	}

	stored := tb.Med(med.ID)
	if stored.Status != domain.MedStatusActive {
		t.Fatalf("status = %q, want active", stored.Status)
	}

	if !stored.CreatedAt.Equal(med.CreatedAt.Truncate(time.Second)) {
		t.Fatalf("created at = %v, want %v", stored.CreatedAt, med.CreatedAt)
	}

	if len(stored.Times) != 1 || stored.Times[0].Clock != mwClock(t, mwNoonClock) ||
		stored.Times[0].Dose != mwEveningDose {
		t.Fatalf("times = %+v", stored.Times)
	}

	if sent := mwLastSent(t, tb); sent.Text != texts.SavedEdit || sent.Reply == nil {
		t.Fatalf("saved edit = %q %v", sent.Text, sent.Reply)
	}

	if tb.Triggers() != 1 {
		t.Fatalf("triggers = %d, want 1", tb.Triggers())
	}

	if state := mwDialogState(t, tb); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestMedWizardSaveAtLimitStoresNothing(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	tb.NewUser(mwChatOther)

	for index := range mwMedLimit - 1 {
		mwSeed(t, tb, fmt.Sprintf("Лекарство %02d", index), domain.MedStatusActive)
	}

	mwWalkSummary(t, tb)
	mwSeed(t, tb, "Последнее", domain.MedStatusActive)
	mwPointDraftAtOtherChat(t, tb)

	sentBefore := len(tb.Sent())
	mwTap(t, tb, messages.CBWizardSave())

	if len(tb.Sent()) != sentBefore {
		t.Fatalf("save at the limit sent %d messages", len(tb.Sent())-sentBefore)
	}

	if got := mwLastToast(t, tb); got != texts.LimitReached {
		t.Fatalf("toast = %q, want %q", got, texts.LimitReached)
	}

	if got := mwMedicationCount(t, tb, tb.ChatID); got != mwMedLimit {
		t.Fatalf("medications = %d, want %d", got, mwMedLimit)
	}

	if got := mwMedicationCount(t, tb, mwChatOther); got != 0 {
		t.Fatalf("medications of the draft chat = %d, want 0", got)
	}

	if state := mwDialogState(t, tb); state != domain.DialogMedSummary {
		t.Fatalf("dialog state = %q, want summary", state)
	}

	if tb.Triggers() != 0 {
		t.Fatalf("triggers = %d, want 0", tb.Triggers())
	}
}

func TestMedWizardAbortWithoutWizardAnswersStale(t *testing.T) {
	tb := mwNewBot(t)

	sentBefore := len(tb.Sent())
	editsBefore := len(tb.Edits())

	mwTap(t, tb, messages.CBWizardAbort())

	if got := mwLastToast(t, tb); got != messages.CoreRU().StaleButton {
		t.Fatalf("toast = %q, want %q", got, messages.CoreRU().StaleButton)
	}

	if got := len(tb.Toasts()); got != 1 {
		t.Fatalf("toasts = %d, want 1", got)
	}

	if len(tb.Sent()) != sentBefore || len(tb.Edits()) != editsBefore {
		t.Fatalf(
			"abort at idle changed messages: sent %d->%d edits %d->%d",
			sentBefore, len(tb.Sent()), editsBefore, len(tb.Edits()),
		)
	}

	if state := mwDialogState(t, tb); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}
