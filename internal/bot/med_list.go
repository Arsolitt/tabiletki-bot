package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

const (
	mwPageSize      = 8
	mwLegacyPage    = 0
	mwListExtraRows = 2
)

func (b *Bot) mwListCommand(ctx context.Context, msg telego.Message) error {
	chatID := msg.Chat.ID

	text, rows, empty, err := b.mwListScreen(ctx, chatID, mwLegacyPage)
	if err != nil {
		return err
	}

	if empty {
		return b.sendMenu(ctx, chatID, text)
	}

	return b.sendInline(ctx, chatID, text, rows)
}

func (b *Bot) mwListPage(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	page, ok := mwArg(parts)
	if !ok || page < 0 {
		return b.stale(ctx, q.ID)
	}

	text, rows, _, err := b.mwListScreen(ctx, chatID, int(page))
	if err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) mwArchivePage(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	page, ok := mwArg(parts)
	if !ok || page < 0 {
		return b.stale(ctx, q.ID)
	}

	text, rows, err := b.mwArchiveScreen(ctx, chatID, int(page))
	if err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) mwListScreen(
	ctx context.Context, chatID int64, page int,
) (string, [][]domain.Button, bool, error) {
	texts := messages.WizardRU()

	active, err := b.store.ListMedications(ctx, chatID, domain.MedStatusActive)
	if err != nil {
		return "", nil, false, err
	}

	paused, err := b.store.ListMedications(ctx, chatID, domain.MedStatusPaused)
	if err != nil {
		return "", nil, false, err
	}

	items := make([]domain.Medication, 0, len(active)+len(paused))
	items = append(items, active...)
	items = append(items, paused...)

	archiveRow := [][]domain.Button{{{Text: texts.Archive, CallbackData: messages.CBMedArchive(mwLegacyPage)}}}

	if len(items) == 0 {
		archived, err := b.store.ListMedications(
			ctx, chatID, domain.MedStatusCancelled, domain.MedStatusFinished,
		)
		if err != nil {
			return "", nil, false, err
		}

		if len(archived) == 0 {
			return texts.ListEmpty, archiveRow, true, nil
		}

		return texts.ListTitle, archiveRow, false, nil
	}

	page = mwClampPage(page, mwPageCount(len(items)))
	start := page * mwPageSize
	end := min(start+mwPageSize, len(items))
	slice := items[start:end]

	rows := make([][]domain.Button, 0, len(slice)+mwListExtraRows)
	pausedOnPage := false

	for _, med := range slice {
		rows = append(rows, []domain.Button{{
			Text:         med.Name,
			CallbackData: messages.CBMedCard(med.ID),
		}})
		pausedOnPage = pausedOnPage || med.Status == domain.MedStatusPaused
	}

	rows = append(rows, mwPagingRows(page, mwPageCount(len(items)), messages.CBMedList)...)
	rows = append(rows, []domain.Button{{
		Text:         texts.Archive,
		CallbackData: messages.CBMedArchive(mwLegacyPage),
	}})

	text := texts.ListTitle
	if pausedOnPage {
		text = strings.Join([]string{texts.ListTitle, texts.ListPaused}, blockSeparator)
	}

	return text, rows, false, nil
}

func (b *Bot) mwArchiveScreen(ctx context.Context, chatID int64, page int) (string, [][]domain.Button, error) {
	texts := messages.WizardRU()

	archived, err := b.store.ListMedications(
		ctx, chatID, domain.MedStatusCancelled, domain.MedStatusFinished,
	)
	if err != nil {
		return "", nil, err
	}

	rows := make([][]domain.Button, 0, len(archived)+mwListExtraRows)

	if len(archived) == 0 {
		rows = append(rows, []domain.Button{{
			Text:         texts.Back,
			CallbackData: messages.CBMedList(mwLegacyPage),
		}})

		return texts.ArchiveTitle, rows, nil
	}

	page = mwClampPage(page, mwPageCount(len(archived)))
	start := page * mwPageSize
	end := min(start+mwPageSize, len(archived))

	for _, med := range archived[start:end] {
		rows = append(rows, []domain.Button{{
			Text:         texts.ArchiveLabel(med),
			CallbackData: messages.CBMedCard(med.ID),
		}})
	}

	rows = append(rows, mwPagingRows(page, mwPageCount(len(archived)), messages.CBMedArchive)...)
	rows = append(rows, []domain.Button{{
		Text:         texts.Back,
		CallbackData: messages.CBMedList(mwLegacyPage),
	}})

	return texts.ArchiveTitle, rows, nil
}

func mwPagingRows(page, pages int, build func(int) string) [][]domain.Button {
	texts := messages.WizardRU()

	row := make([]domain.Button, 0, callbackArgParts)
	if page > 0 {
		row = append(row, domain.Button{Text: texts.PrevPage, CallbackData: build(page - 1)})
	}

	if page < pages-1 {
		row = append(row, domain.Button{Text: texts.NextPage, CallbackData: build(page + 1)})
	}

	if len(row) == 0 {
		return nil
	}

	return [][]domain.Button{row}
}

func mwPageCount(items int) int {
	return (items + mwPageSize - 1) / mwPageSize
}

func mwClampPage(page, pages int) int {
	switch {
	case page < 0:
		return 0
	case page >= pages:
		return pages - 1
	default:
		return page
	}
}

func mwCardScreen(med domain.Medication, defaultLead int) (string, [][]domain.Button) {
	texts := messages.WizardRU()

	edit := domain.Button{Text: texts.Edit, CallbackData: messages.CBMedEdit(med.ID)}
	back := domain.Button{Text: texts.BackToList, CallbackData: messages.CBMedList(mwLegacyPage)}

	var rows [][]domain.Button

	switch med.Status {
	case domain.MedStatusActive:
		rows = [][]domain.Button{
			{edit},
			{
				{Text: texts.Pause, CallbackData: messages.CBMedPause(med.ID)},
				{Text: texts.CancelText, CallbackData: messages.CBMedCancel(med.ID)},
			},
			{back},
		}
	case domain.MedStatusPaused:
		rows = [][]domain.Button{
			{edit},
			{
				{Text: texts.Unpause, CallbackData: messages.CBMedUnpause(med.ID)},
				{Text: texts.CancelText, CallbackData: messages.CBMedCancel(med.ID)},
			},
			{back},
		}
	case domain.MedStatusCancelled, domain.MedStatusFinished:
		rows = [][]domain.Button{
			{{Text: texts.Resume, CallbackData: messages.CBMedResume(med.ID)}},
			{{Text: texts.BackToArch, CallbackData: messages.CBMedArchive(mwLegacyPage)}},
		}
	default:
		rows = [][]domain.Button{{back}}
	}

	return texts.Card(med, defaultLead), rows
}

func (b *Bot) mwShowCard(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	id, ok := mwArg(parts)
	if !ok || id <= 0 {
		return b.stale(ctx, q.ID)
	}

	med, ok, err := b.mwOwnedMedication(ctx, q.ID, chatID, id)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwCardScreen(med, lead)

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) mwStartEdit(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	id, ok := mwArg(parts)
	if !ok || id <= 0 {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	med, ok, err := b.mwOwnedMedication(ctx, q.ID, chatID, id)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	if med.Status.IsArchived() {
		return b.stale(ctx, q.ID)
	}

	draft := wizardDraft{Med: med, Editing: true}
	text, rows := mwNameScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedName, draft, text, rows)
}

func (b *Bot) mwPause(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	return b.mwChangeStatus(ctx, q, chatID, messageID, parts, domain.MedStatusPaused, true)
}

func (b *Bot) mwUnpause(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	return b.mwChangeStatus(ctx, q, chatID, messageID, parts, domain.MedStatusActive, false)
}

func (b *Bot) mwCancelCourse(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	return b.mwChangeStatus(ctx, q, chatID, messageID, parts, domain.MedStatusCancelled, true)
}

func (b *Bot) mwChangeStatus(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	parts []string,
	to domain.MedicationStatus,
	reset bool,
) error {
	id, ok := mwArg(parts)
	if !ok || id <= 0 {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	med, ok, err := b.mwOwnedMedication(ctx, q.ID, chatID, id)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	if _, err := med.Status.Transition(to); err != nil {
		return b.stale(ctx, q.ID)
	}

	if reset {
		ids, err := b.store.ResetFutureScheduleByMedication(ctx, chatID, id, b.now())
		if err != nil {
			return err
		}

		if err := b.redrawReminders(ctx, ids); err != nil {
			return err
		}
	}

	updated, err := b.store.TransitionMedicationStatus(ctx, chatID, id, to, b.now())
	if err != nil {
		if errors.Is(err, domain.ErrInvalidTransition) {
			return b.stale(ctx, q.ID)
		}

		return err
	}

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwCardScreen(updated, lead)
	if err := b.edit(ctx, chatID, messageID, text, rows); err != nil {
		return err
	}

	b.trigger()

	return b.toast(ctx, q.ID, mwStatusToast(to))
}

func (b *Bot) mwCancelPrompt(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	id, ok := mwArg(parts)
	if !ok || id <= 0 {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	med, ok, err := b.mwOwnedMedication(ctx, q.ID, chatID, id)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	if _, err := med.Status.Transition(domain.MedStatusCancelled); err != nil {
		return b.stale(ctx, q.ID)
	}

	texts := messages.WizardRU()
	rows := [][]domain.Button{{
		{Text: texts.YesCancel, CallbackData: messages.CBMedCancelYes(id)},
		{Text: texts.Back, CallbackData: messages.CBMedCard(id)},
	}}

	return b.edit(ctx, chatID, messageID, fmt.Sprintf(texts.CancelCoursePromptFmt, med.Name), rows)
}

func (b *Bot) mwResumePrompt(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, parts []string,
) error {
	id, ok := mwArg(parts)
	if !ok || id <= 0 {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	med, ok, err := b.mwOwnedMedication(ctx, q.ID, chatID, id)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	if !med.Status.IsArchived() {
		return b.stale(ctx, q.ID)
	}

	draft := resumeDraft{MedID: id, MessageID: messageID}
	payload, err := json.Marshal(draft)
	if err != nil {
		return fmt.Errorf("encode resume draft: %w", err)
	}

	if err := b.saveDialog(ctx, chatID, domain.DialogMedResumeEndDate, string(payload)); err != nil {
		return err
	}

	text, rows := mwResumeScreen()

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) mwOwnedMedication(
	ctx context.Context, callbackID string, chatID, medID int64,
) (domain.Medication, bool, error) {
	med, err := b.store.GetMedication(ctx, chatID, medID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Medication{}, false, b.stale(ctx, callbackID)
	}

	if err != nil {
		return domain.Medication{}, false, err
	}

	return med, true, nil
}

func mwStatusToast(to domain.MedicationStatus) string {
	texts := messages.WizardRU()

	switch to {
	case domain.MedStatusActive:
		return texts.UnpausedToast
	case domain.MedStatusPaused:
		return texts.PausedToast
	case domain.MedStatusCancelled, domain.MedStatusFinished:
		return texts.CancelledToast
	default:
		return ""
	}
}
