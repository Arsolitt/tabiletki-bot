package bot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
	"github.com/Arsolitt/tabiletki_bot/internal/testutil/fakeapi"
)

const (
	mwFirstPageSize   = 8
	mwPagesMedCount   = 9
	mwCardMessageID   = 7
	mwActionMsgID     = 8
	mwResumeCardID    = 9
	mwReminderMsgID   = 777
	mwReminderLeadID  = 1
	mwButtonTextLimit = 64
)

func mwCards(rows [][]domain.Button) []string {
	data := make([]string, 0, len(rows))

	for _, row := range rows {
		for _, button := range row {
			if strings.HasPrefix(button.CallbackData, messages.PrefixMed+"v:") {
				data = append(data, button.CallbackData)
			}
		}
	}

	return data
}

func TestMedListEmpty(t *testing.T) {
	tb := mwNewBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/list"))

	sent := mwLastSent(t, tb)
	if sent.Text != messages.WizardRU().ListEmpty {
		t.Fatalf("list text = %q, want empty", sent.Text)
	}

	if sent.Reply == nil || sent.Inline != nil {
		t.Fatalf("empty list keyboard = %v / %v, want menu", sent.Inline, sent.Reply)
	}
}

func TestMedListSections(t *testing.T) {
	tb := mwNewBot(t)

	first := mwSeed(t, tb, "Альфа", domain.MedStatusActive)
	second := mwSeed(t, tb, "Бета", domain.MedStatusActive)
	paused := mwSeed(t, tb, "Гамма", domain.MedStatusPaused)

	tb.Do(tb.Cmd(tb.ChatID, "/list"))

	texts := messages.WizardRU()
	sent := mwLastSent(t, tb)
	if sent.Text != texts.ListTitle+"\n\n"+texts.ListPaused {
		t.Fatalf("list text = %q, want title and paused", sent.Text)
	}

	want := []string{
		messages.CBMedCard(first.ID),
		messages.CBMedCard(second.ID),
		messages.CBMedCard(paused.ID),
	}

	if got := mwCards(sent.Inline); len(got) != len(want) {
		t.Fatalf("list buttons = %v, want %v", got, want)
	}

	for index, data := range want {
		if got := mwCards(sent.Inline)[index]; got != data {
			t.Fatalf("button %d = %q, want %q", index, got, data)
		}
	}

	if !mwHasButton(sent.Inline, messages.CBMedArchive(0)) {
		t.Fatal("list has no archive button")
	}
}

func TestMedListPaging(t *testing.T) {
	tb := mwNewBot(t)

	seeded := make(map[string]domain.Medication, mwPagesMedCount)
	for index := 1; index <= mwPagesMedCount; index++ {
		name := fmt.Sprintf("M%02d", index)
		seeded[name] = mwSeed(t, tb, name, domain.MedStatusActive)
	}

	tb.Do(tb.Cmd(tb.ChatID, "/list"))

	texts := messages.WizardRU()
	sent := mwLastSent(t, tb)
	if sent.Text != texts.ListTitle {
		t.Fatalf("first page text = %q, want %q", sent.Text, texts.ListTitle)
	}

	if got := mwCards(sent.Inline); len(got) != mwFirstPageSize {
		t.Fatalf("first page buttons = %v, want %d", got, mwFirstPageSize)
	}

	if !mwHasButton(sent.Inline, messages.CBMedList(1)) {
		t.Fatal("first page has no next button")
	}

	mwTap(t, tb, messages.CBMedList(1))

	edit := mwLastEdit(t, tb)
	if edit.Text != texts.ListTitle {
		t.Fatalf("second page text = %q, want %q", edit.Text, texts.ListTitle)
	}

	last := seeded[fmt.Sprintf("M%02d", mwPagesMedCount)]
	if got := mwCards(edit.Inline); len(got) != 1 || got[0] != messages.CBMedCard(last.ID) {
		t.Fatalf("second page buttons = %v", got)
	}

	if !mwHasButton(edit.Inline, messages.CBMedList(0)) {
		t.Fatal("second page has no previous button")
	}

	mwTap(t, tb, messages.CBMedList(0))

	edit = mwLastEdit(t, tb)
	if got := mwCards(edit.Inline); len(got) != mwFirstPageSize {
		t.Fatalf("back page buttons = %v, want %d", got, mwFirstPageSize)
	}

	if !mwHasButton(edit.Inline, messages.CBMedList(1)) {
		t.Fatal("back page has no next button")
	}
}

func TestMedListSeparatesPausedPages(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()
	longName := strings.Repeat("😀", 32) + strings.Repeat("я", 32)

	if runes := len([]rune(longName)); runes != mwButtonTextLimit {
		t.Fatalf("long test name has %d runes, want %d", runes, mwButtonTextLimit)
	}

	active := make([]domain.Medication, 0, 6)
	for index := range 5 {
		active = append(active, mwSeed(t, tb, fmt.Sprintf("A%02d", index), domain.MedStatusActive))
	}

	longActive := mwSeed(t, tb, longName, domain.MedStatusActive)
	active = append(active, longActive)

	paused := make([]domain.Medication, 0, 5)
	for index := range 5 {
		paused = append(paused, mwSeed(t, tb, fmt.Sprintf("P%02d", index), domain.MedStatusPaused))
	}

	archived := mwSeed(t, tb, longName, domain.MedStatusCancelled)

	tb.Do(tb.Cmd(tb.ChatID, "/list"))

	sent := mwLastSent(t, tb)
	if sent.Text != texts.ListTitle {
		t.Fatalf("first page text = %q, want %q", sent.Text, texts.ListTitle)
	}

	if strings.Contains(sent.Text, texts.ListPaused) {
		t.Fatalf("first page glues %q above active buttons", texts.ListPaused)
	}

	cards := mwCards(sent.Inline)
	if len(cards) != len(active) {
		t.Fatalf("first page buttons = %v, want %d active cards", cards, len(active))
	}

	for _, rows := range sent.Inline {
		for _, button := range rows {
			mwRequireButtonText(t, button.Text)
		}
	}

	longLabel := mwButtonText(t, sent.Inline, messages.CBMedCard(longActive.ID))
	if longLabel == longName {
		t.Fatalf("active label %q keeps all %d UTF-16 code units", longLabel, testUTF16Units(longName))
	}

	if !strings.HasPrefix(fmt.Sprintf(texts.MedRowFmt, longName), longLabel) {
		t.Fatalf("active label %q is not a prefix of %q", longLabel, longName)
	}

	if !mwHasButton(sent.Inline, messages.CBMedList(1)) {
		t.Fatal("first page has no next button")
	}

	mwTap(t, tb, messages.CBMedList(1))

	edit := mwLastEdit(t, tb)
	if edit.Text != texts.ListPaused {
		t.Fatalf("second page text = %q, want %q", edit.Text, texts.ListPaused)
	}

	if got := mwCards(edit.Inline); len(got) != len(paused) {
		t.Fatalf("second page buttons = %v, want %d paused cards", got, len(paused))
	}

	for index, med := range paused {
		if got := mwCards(edit.Inline)[index]; got != messages.CBMedCard(med.ID) {
			t.Fatalf("paused button %d = %q, want %q", index, got, messages.CBMedCard(med.ID))
		}
	}

	if !mwHasButton(edit.Inline, messages.CBMedList(0)) {
		t.Fatal("second page has no previous button")
	}

	if mwHasButton(edit.Inline, messages.CBMedList(2)) {
		t.Fatal("second page has a next button")
	}

	mwTap(t, tb, messages.CBMedArchive(0))

	edit = mwLastEdit(t, tb)
	if edit.Text != texts.ArchiveTitle {
		t.Fatalf("archive text = %q, want %q", edit.Text, texts.ArchiveTitle)
	}

	fullLabel := fmt.Sprintf(texts.MedRowFmt, fmt.Sprintf(texts.ArchivedCancelledFmt, longName))
	archiveLabel := mwButtonText(t, edit.Inline, messages.CBMedCard(archived.ID))
	mwRequireButtonText(t, archiveLabel)

	if archiveLabel == fullLabel {
		t.Fatalf("archive label %q keeps all %d UTF-16 code units", archiveLabel, testUTF16Units(fullLabel))
	}

	if !strings.HasPrefix(fullLabel, archiveLabel) {
		t.Fatalf("archive label %q is not a prefix of %q", archiveLabel, fullLabel)
	}
}

func mwRequireButtonText(t *testing.T, label string) {
	t.Helper()

	if units := testUTF16Units(label); units > mwButtonTextLimit {
		t.Fatalf("button label %q has %d UTF-16 code units, want at most %d", label, units, mwButtonTextLimit)
	}
}

func TestMedUnpauseTriggersWhenCardEditFails(t *testing.T) {
	tb := mwNewBot(t)
	med := mwSeed(t, tb, mwMedName, domain.MedStatusPaused)

	tb.Fake.FailNext(fakeapi.ScriptedError{
		Method:      methodEditMessage,
		Code:        http.StatusBadRequest,
		Description: "Bad Request: broken edit",
	})

	err := tb.Dispatch(
		context.Background(),
		tb.Press(tb.ChatID, mwActionMsgID, messages.CBMedUnpause(med.ID)),
	)
	if err == nil {
		t.Fatal("unpause with a failing card edit succeeded")
	}

	if stored := tb.Med(med.ID); stored.Status != domain.MedStatusActive {
		t.Fatalf("status = %q, want active", stored.Status)
	}

	if triggers := tb.Triggers(); triggers != 1 {
		t.Fatalf("triggers = %d, want 1 despite the failed card edit", triggers)
	}
}

func TestMedCardButtons(t *testing.T) {
	texts := messages.WizardRU()

	t.Run("active", func(t *testing.T) {
		tb := mwNewBot(t)
		end := mwTomorrow(t)
		med := tb.SeedMed(domain.Medication{
			Name:       mwMedName,
			Note:       mwNoteText,
			DayPattern: domain.DayPatternEveryDay,
			Times:      []domain.MedicationTime{{Clock: mwClock(t, mwMorningClock), Dose: mwMorningDose}},
			EndDate:    &end,
		})

		mwTapAt(t, tb, mwCardMessageID, messages.CBMedCard(med.ID))

		edit := mwLastEdit(t, tb)
		if edit.MessageID != mwCardMessageID {
			t.Fatalf("card message = %d, want %d", edit.MessageID, mwCardMessageID)
		}

		for _, fragment := range []string{mwMedName, mwNoteText, texts.StatusActive, "• 09:00 — 1 таблетка"} {
			if !strings.Contains(edit.Text, fragment) {
				t.Fatalf("card %q has no %q", edit.Text, fragment)
			}
		}

		for _, data := range []string{
			messages.CBMedEdit(med.ID),
			messages.CBMedPause(med.ID),
			messages.CBMedCancel(med.ID),
			messages.CBMedList(0),
		} {
			if !mwHasButton(edit.Inline, data) {
				t.Fatalf("active card has no %q", data)
			}
		}

		if mwHasButton(edit.Inline, messages.CBMedUnpause(med.ID)) {
			t.Fatal("active card offers unpause")
		}
	})

	t.Run("paused", func(t *testing.T) {
		tb := mwNewBot(t)
		med := mwSeed(t, tb, mwMedName, domain.MedStatusPaused)

		mwTapAt(t, tb, mwCardMessageID, messages.CBMedCard(med.ID))

		edit := mwLastEdit(t, tb)
		if !strings.Contains(edit.Text, texts.StatusPaused) {
			t.Fatalf("card = %q, want paused status", edit.Text)
		}

		for _, data := range []string{
			messages.CBMedEdit(med.ID),
			messages.CBMedUnpause(med.ID),
			messages.CBMedCancel(med.ID),
			messages.CBMedList(0),
		} {
			if !mwHasButton(edit.Inline, data) {
				t.Fatalf("paused card has no %q", data)
			}
		}

		if mwHasButton(edit.Inline, messages.CBMedPause(med.ID)) {
			t.Fatal("paused card offers pause")
		}
	})

	t.Run("archived", func(t *testing.T) {
		tb := mwNewBot(t)
		med := mwSeed(t, tb, mwMedName, domain.MedStatusCancelled)

		mwTapAt(t, tb, mwCardMessageID, messages.CBMedCard(med.ID))

		edit := mwLastEdit(t, tb)
		if !strings.Contains(edit.Text, texts.StatusCancelled) {
			t.Fatalf("card = %q, want cancelled status", edit.Text)
		}

		if !mwHasButton(edit.Inline, messages.CBMedResume(med.ID)) {
			t.Fatal("archived card has no resume button")
		}

		if !mwHasButton(edit.Inline, messages.CBMedArchive(0)) {
			t.Fatal("archived card has no back to archive button")
		}

		if mwHasButton(edit.Inline, messages.CBMedEdit(med.ID)) {
			t.Fatal("archived card offers edit")
		}
	})
}

func mwSeedSchedule(t *testing.T, tb *testBot, med domain.Medication) domain.Intake {
	t.Helper()

	ctx := context.Background()
	now := time.Now()

	intake, err := tb.Store.EnsureIntake(ctx, domain.Intake{
		ChatID:       tb.ChatID,
		MedicationID: med.ID,
		LocalDate:    mwTomorrow(t),
		Clock:        mwClock(t, mwMorningClock),
		Dose:         mwMorningDose,
		ScheduledAt:  now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("seed intake: %v", err)
	}

	if _, _, err := tb.Store.EnsureReminder(ctx, domain.Reminder{
		ChatID:      tb.ChatID,
		IntakeID:    intake.ID,
		Kind:        domain.ReminderEarly,
		LeadMinutes: fixtureLead,
		FireAt:      now.Add(-time.Minute),
		Status:      domain.ReminderScheduled,
	}); err != nil {
		t.Fatalf("seed reminder: %v", err)
	}

	messageID, err := tb.Store.CreateReminderMessage(ctx, domain.ReminderMessage{
		ChatID:      tb.ChatID,
		Kind:        domain.ReminderEarly,
		IntakeClock: intake.Clock,
		ScheduledAt: intake.ScheduledAt,
		LeadMinutes: fixtureLead,
		Items: []domain.ReminderMessageItem{{
			IntakeID:     intake.ID,
			MedName:      med.Name,
			Dose:         mwMorningDose,
			IntakeStatus: domain.IntakePending,
		}},
	})
	if err != nil {
		t.Fatalf("seed reminder message: %v", err)
	}

	if err := tb.Store.CommitReminderSent(ctx, storage.CommitSent{
		Cutoff:     now,
		SentAt:     now,
		Kind:       domain.ReminderEarly,
		IntakeIDs:  []int64{intake.ID},
		MessageID:  messageID,
		TelegramID: mwReminderMsgID,
	}); err != nil {
		t.Fatalf("mark reminder message delivered: %v", err)
	}

	return intake
}

func TestMedPauseClearsSchedule(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	med := mwSeed(t, tb, mwMedName, domain.MedStatusActive)
	intake := mwSeedSchedule(t, tb, med)

	due, err := tb.Store.ListDueReminders(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("list due reminders: %v", err)
	}

	if len(due) != mwReminderLeadID {
		t.Fatalf("due reminders = %d, want %d", len(due), mwReminderLeadID)
	}

	mwTapAt(t, tb, mwCardMessageID, messages.CBMedCard(med.ID))
	mwTapAt(t, tb, mwActionMsgID, messages.CBMedPause(med.ID))

	if got := mwLastToast(t, tb); got != texts.PausedToast {
		t.Fatalf("toast = %q, want %q", got, texts.PausedToast)
	}

	if stored := tb.Med(med.ID); stored.Status != domain.MedStatusPaused {
		t.Fatalf("status = %q, want paused", stored.Status)
	}

	if _, err := tb.Store.GetIntake(context.Background(), intake.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("future intake still exists: %v", err)
	}

	due, err = tb.Store.ListDueReminders(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("list due reminders after pause: %v", err)
	}

	if len(due) != 0 {
		t.Fatalf("due reminders after pause = %d, want 0", len(due))
	}

	redrawn := false
	for _, edit := range tb.Edits() {
		if edit.MessageID == mwReminderMsgID && edit.Text == messages.ReminderRU().Empty {
			redrawn = true
		}
	}

	if !redrawn {
		t.Fatalf("reminder message %d was not redrawn: %v", mwReminderMsgID, tb.Edits())
	}

	edit := mwLastEdit(t, tb)
	if !strings.Contains(edit.Text, texts.StatusPaused) {
		t.Fatalf("card = %q, want paused status", edit.Text)
	}

	if !mwHasButton(edit.Inline, messages.CBMedUnpause(med.ID)) {
		t.Fatal("paused card has no unpause button")
	}

	if tb.Triggers() != 1 {
		t.Fatalf("triggers = %d, want 1", tb.Triggers())
	}

	mwTapAt(t, tb, mwActionMsgID, messages.CBMedUnpause(med.ID))

	if stored := tb.Med(med.ID); stored.Status != domain.MedStatusActive {
		t.Fatalf("status after unpause = %q, want active", stored.Status)
	}

	if got := mwLastToast(t, tb); got != texts.UnpausedToast {
		t.Fatalf("toast = %q, want %q", got, texts.UnpausedToast)
	}

	if tb.Triggers() != 2 {
		t.Fatalf("triggers = %d, want 2", tb.Triggers())
	}
}

func TestMedCancelFlow(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	med := mwSeed(t, tb, mwMedName, domain.MedStatusActive)

	mwTapAt(t, tb, mwCardMessageID, messages.CBMedCard(med.ID))
	mwTapAt(t, tb, mwActionMsgID, messages.CBMedCancel(med.ID))

	edit := mwLastEdit(t, tb)
	wantPrompt := fmt.Sprintf(texts.CancelCoursePromptFmt, mwMedName)
	if edit.Text != wantPrompt {
		t.Fatalf("prompt = %q, want %q", edit.Text, wantPrompt)
	}

	if !mwHasButton(edit.Inline, messages.CBMedCancelYes(med.ID)) {
		t.Fatal("prompt has no confirm button")
	}

	if !mwHasButton(edit.Inline, messages.CBMedCard(med.ID)) {
		t.Fatal("prompt has no back button")
	}

	mwTapAt(t, tb, mwActionMsgID, messages.CBMedCard(med.ID))

	if stored := tb.Med(med.ID); stored.Status != domain.MedStatusActive {
		t.Fatalf("status after back = %q, want active", stored.Status)
	}

	mwTapAt(t, tb, mwActionMsgID, messages.CBMedCancel(med.ID))
	mwTapAt(t, tb, mwActionMsgID, messages.CBMedCancelYes(med.ID))

	if stored := tb.Med(med.ID); stored.Status != domain.MedStatusCancelled {
		t.Fatalf("status = %q, want cancelled", stored.Status)
	}

	if got := mwLastToast(t, tb); got != texts.CancelledToast {
		t.Fatalf("toast = %q, want %q", got, texts.CancelledToast)
	}

	if tb.Triggers() != 1 {
		t.Fatalf("triggers = %d, want 1", tb.Triggers())
	}

	edit = mwLastEdit(t, tb)
	if !strings.Contains(edit.Text, texts.StatusCancelled) {
		t.Fatalf("card = %q, want cancelled status", edit.Text)
	}

	mwTapAt(t, tb, mwActionMsgID, messages.CBMedArchive(0))

	edit = mwLastEdit(t, tb)
	if edit.Text != texts.ArchiveTitle {
		t.Fatalf("archive text = %q, want %q", edit.Text, texts.ArchiveTitle)
	}

	if !mwHasButton(edit.Inline, messages.CBMedCard(med.ID)) {
		t.Fatal("cancelled medication is not in the archive")
	}
}

func TestMedResumeFlow(t *testing.T) {
	texts := messages.WizardRU()

	t.Run("without date", func(t *testing.T) {
		tb := mwNewBot(t)
		med := mwSeed(t, tb, mwMedName, domain.MedStatusCancelled)

		mwTapAt(t, tb, mwResumeCardID, messages.CBMedCard(med.ID))
		mwTapAt(t, tb, mwResumeCardID, messages.CBMedResume(med.ID))

		edit := mwLastEdit(t, tb)
		if edit.Text != texts.ResumePrompt {
			t.Fatalf("resume prompt = %q, want %q", edit.Text, texts.ResumePrompt)
		}

		if !mwHasButton(edit.Inline, messages.CBWizardSkip()) {
			t.Fatal("resume prompt has no no-date button")
		}

		if !mwHasButton(edit.Inline, messages.CBWizardAbort()) {
			t.Fatal("resume prompt has no cancel button")
		}

		mwTapAt(t, tb, mwResumeCardID, messages.CBWizardSkip())

		edit = mwLastEdit(t, tb)
		if edit.MessageID != mwResumeCardID {
			t.Fatalf("resumed card message = %d, want %d", edit.MessageID, mwResumeCardID)
		}

		if !strings.Contains(edit.Text, texts.StatusActive) {
			t.Fatalf("resumed card = %q, want active status", edit.Text)
		}

		stored := tb.Med(med.ID)
		if stored.Status != domain.MedStatusActive || stored.EndDate != nil {
			t.Fatalf("resumed medication = %+v", stored)
		}

		if got := mwLastToast(t, tb); got != texts.ResumedToast {
			t.Fatalf("toast = %q, want %q", got, texts.ResumedToast)
		}

		if state := mwDialogState(t, tb); state != domain.DialogIdle {
			t.Fatalf("dialog state = %q, want idle", state)
		}

		if tb.Triggers() != 1 {
			t.Fatalf("triggers = %d, want 1", tb.Triggers())
		}
	})

	t.Run("past date", func(t *testing.T) {
		tb := mwNewBot(t)
		med := mwSeed(t, tb, mwMedName, domain.MedStatusFinished)

		mwTapAt(t, tb, mwResumeCardID, messages.CBMedCard(med.ID))
		mwTapAt(t, tb, mwResumeCardID, messages.CBMedResume(med.ID))
		mwSend(t, tb, mwYesterday(t))

		if sent := mwLastSent(t, tb); sent.Text != texts.DatePast {
			t.Fatalf("answer = %q, want %q", sent.Text, texts.DatePast)
		}

		if stored := tb.Med(med.ID); stored.Status != domain.MedStatusFinished {
			t.Fatalf("status = %q, want finished", stored.Status)
		}

		if state := mwDialogState(t, tb); state != domain.DialogMedResumeEndDate {
			t.Fatalf("dialog state = %q, want resume", state)
		}
	})

	t.Run("with date", func(t *testing.T) {
		tb := mwNewBot(t)
		med := mwSeed(t, tb, mwMedName, domain.MedStatusCancelled)

		mwTapAt(t, tb, mwResumeCardID, messages.CBMedCard(med.ID))
		mwTapAt(t, tb, mwResumeCardID, messages.CBMedResume(med.ID))
		mwSend(t, tb, mwEndDateText)

		stored := tb.Med(med.ID)
		if stored.Status != domain.MedStatusActive {
			t.Fatalf("status = %q, want active", stored.Status)
		}

		if stored.EndDate == nil || *stored.EndDate != mwDate(t, mwEndDateText) {
			t.Fatalf("end date = %v, want %s", stored.EndDate, mwEndDateText)
		}

		edit := mwLastEdit(t, tb)
		if edit.MessageID != mwResumeCardID || !strings.Contains(edit.Text, texts.StatusActive) {
			t.Fatalf("resumed card = %d %q", edit.MessageID, edit.Text)
		}

		if state := mwDialogState(t, tb); state != domain.DialogIdle {
			t.Fatalf("dialog state = %q, want idle", state)
		}

		if tb.Triggers() != 1 {
			t.Fatalf("triggers = %d, want 1", tb.Triggers())
		}
	})
}

func TestMedArchiveScreen(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	cancelled := mwSeed(t, tb, "Альфа", domain.MedStatusCancelled)
	finished := mwSeed(t, tb, "Бета", domain.MedStatusFinished)

	tb.Do(tb.Cmd(tb.ChatID, "/list"))

	sent := mwLastSent(t, tb)
	if sent.Text != texts.ListTitle {
		t.Fatalf("list text = %q, want %q", sent.Text, texts.ListTitle)
	}

	if !mwHasButton(sent.Inline, messages.CBMedArchive(0)) {
		t.Fatal("list has no archive button")
	}

	mwTap(t, tb, messages.CBMedArchive(0))

	edit := mwLastEdit(t, tb)
	if edit.Text != texts.ArchiveTitle {
		t.Fatalf("archive text = %q, want %q", edit.Text, texts.ArchiveTitle)
	}

	wantCancelled := fmt.Sprintf(texts.MedRowFmt, fmt.Sprintf(texts.ArchivedCancelledFmt, "Альфа"))
	if got := mwButtonText(t, edit.Inline, messages.CBMedCard(cancelled.ID)); got != wantCancelled {
		t.Fatalf("cancelled label = %q, want %q", got, wantCancelled)
	}

	wantFinished := fmt.Sprintf(texts.MedRowFmt, fmt.Sprintf(texts.ArchivedFinishedFmt, "Бета"))
	if got := mwButtonText(t, edit.Inline, messages.CBMedCard(finished.ID)); got != wantFinished {
		t.Fatalf("finished label = %q, want %q", got, wantFinished)
	}

	if !mwHasButton(edit.Inline, messages.CBMedList(0)) {
		t.Fatal("archive has no back button")
	}

	mwTap(t, tb, messages.CBMedList(0))

	edit = mwLastEdit(t, tb)
	if edit.Text != texts.ListTitle {
		t.Fatalf("list text after back = %q, want %q", edit.Text, texts.ListTitle)
	}
}
