package bot

import (
	"context"
	"errors"
	"fmt"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

func (b *Bot) medSteps() map[domain.DialogState]StepFunc {
	steps := make(map[domain.DialogState]StepFunc)
	steps[domain.DialogMedName] = b.mwNameStep
	steps[domain.DialogMedNote] = b.mwNoteStep
	steps[domain.DialogMedTimes] = b.mwTimesStep
	steps[domain.DialogMedDays] = b.mwDaysStep
	steps[domain.DialogMedStartDate] = b.mwStartStep
	steps[domain.DialogMedEndDate] = b.mwEndStep
	steps[domain.DialogMedLeads] = b.mwLeadsStep
	steps[domain.DialogMedLeadsCustom] = b.mwCustomLeadsStep
	steps[domain.DialogMedSummary] = b.mwSummaryStep
	steps[domain.DialogMedResumeEndDate] = b.mwResumeStep

	return steps
}

func mwNameScreen(draft wizardDraft) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	if !draft.Editing {
		return texts.NamePrompt, nil
	}

	return texts.NamePrompt, [][]domain.Button{{
		{Text: texts.Next, CallbackData: messages.CBWizardKeep()},
	}}
}

func mwNoteScreen(draft wizardDraft) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	row := []domain.Button{{Text: texts.Skip, CallbackData: messages.CBWizardSkip()}}

	if draft.Editing && draft.Med.Note != "" {
		row = append(row, domain.Button{Text: texts.Next, CallbackData: messages.CBWizardKeep()})
	}

	return texts.NotePrompt, [][]domain.Button{row}
}

func mwTimesScreen(draft wizardDraft) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	rows := make([][]domain.Button, 0, len(draft.Med.Times)+1)

	for position, slot := range draft.Med.Times {
		rows = append(rows, []domain.Button{{
			Text:         texts.TimeRemoveLabel(slot.Clock, slot.Dose),
			CallbackData: messages.CBWizardTimeRemove(position),
		}})
	}

	rows = append(rows, []domain.Button{{Text: texts.Done, CallbackData: messages.CBWizardTimesDone()}})

	return texts.TimesPrompt, rows
}

func mwDaysScreen(draft wizardDraft) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	mask := mwEffectiveMask(draft)
	names := texts.DayNames()
	toggles := make([]domain.Button, 0, len(names))

	for index, name := range names {
		toggles = append(toggles, domain.Button{
			Text:         texts.DayLabel(name, mask.Contains(mwWeekday(index))),
			CallbackData: messages.CBWizardDayToggle(index),
		})
	}

	rows := [][]domain.Button{
		toggles,
		{{Text: texts.EveryDay, CallbackData: messages.CBWizardDaysAll()}},
		{{Text: texts.Done, CallbackData: messages.CBWizardDaysDone()}},
	}

	return texts.DaysPrompt, rows
}

func mwStartScreen(draft wizardDraft) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	row := []domain.Button{{Text: texts.Skip, CallbackData: messages.CBWizardSkip()}}

	if draft.Editing && draft.Med.StartDate != nil {
		row = append(row, domain.Button{Text: texts.Next, CallbackData: messages.CBWizardKeep()})
	}

	return texts.StartPrompt, [][]domain.Button{row}
}

func mwEndScreen(draft wizardDraft) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	row := []domain.Button{{Text: texts.Skip, CallbackData: messages.CBWizardSkip()}}

	if draft.Editing && draft.Med.EndDate != nil {
		row = append(row, domain.Button{Text: texts.Next, CallbackData: messages.CBWizardKeep()})
	}

	return texts.EndPrompt, [][]domain.Button{row}
}

func mwLeadsScreen(draft wizardDraft, defaultLead int) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	rows := [][]domain.Button{
		{{Text: fmt.Sprintf(texts.LeadDefaultFmt, messages.FormatLeadRU(defaultLead)),
			CallbackData: messages.CBWizardLeadDefault()}},
		{{Text: texts.LeadCustom, CallbackData: messages.CBWizardLeadCustom()}},
	}

	if draft.Editing && len(draft.Med.CustomLeads) > 0 {
		rows = append(rows, []domain.Button{{
			Text: texts.Next, CallbackData: messages.CBWizardKeep(),
		}})
	}

	return texts.LeadsPrompt, rows
}

func mwCustomLeadsScreen() string {
	return messages.WizardRU().CustomLeadsPrompt
}

func mwSummaryScreen(draft wizardDraft, defaultLead int) (string, [][]domain.Button) {
	texts := messages.WizardRU()
	rows := [][]domain.Button{
		{{Text: texts.Save, CallbackData: messages.CBWizardSave()}},
		{
			{Text: texts.Restart, CallbackData: messages.CBWizardRestart()},
			{Text: texts.Cancel, CallbackData: messages.CBWizardAbort()},
		},
	}

	return texts.Summary(draft.Med, defaultLead), rows
}

func mwResumeScreen() (string, [][]domain.Button) {
	texts := messages.WizardRU()
	rows := [][]domain.Button{{
		{Text: texts.NoDate, CallbackData: messages.CBWizardSkip()},
		{Text: texts.Cancel, CallbackData: messages.CBWizardAbort()},
	}}

	return texts.ResumePrompt, rows
}

func mwEffectiveMask(draft wizardDraft) domain.WeekdayMask {
	switch draft.Med.DayPattern {
	case domain.DayPatternWeekdays:
		return draft.Med.WeekdayMask
	case domain.DayPatternEveryDay:
		return domain.AllWeekdaysMask
	default:
		return 0
	}
}

func (b *Bot) mwAdvanceSend(
	ctx context.Context,
	chatID int64,
	state domain.DialogState,
	draft wizardDraft,
	text string,
	rows [][]domain.Button,
) error {
	if err := b.mwSaveDraft(ctx, chatID, state, draft); err != nil {
		return err
	}

	return b.sendInline(ctx, chatID, text, rows)
}

func (b *Bot) mwAdvanceEdit(
	ctx context.Context,
	chatID int64,
	messageID int,
	state domain.DialogState,
	draft wizardDraft,
	text string,
	rows [][]domain.Button,
) error {
	if err := b.mwSaveDraft(ctx, chatID, state, draft); err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) mwNameStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	name, err := domain.ValidateName(msg.Text)
	if err != nil {
		return b.sendPlain(ctx, msg.Chat.ID, messages.WizardRU().BadName)
	}

	draft.Med.Name = name
	text, rows := mwNoteScreen(draft)

	return b.mwAdvanceSend(ctx, msg.Chat.ID, domain.DialogMedNote, draft, text, rows)
}

func (b *Bot) mwNoteStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	note, err := domain.ValidateNote(msg.Text)
	if err != nil {
		return b.sendPlain(ctx, msg.Chat.ID, messages.WizardRU().BadNote)
	}

	draft.Med.Note = note
	text, rows := mwTimesScreen(draft)

	return b.mwAdvanceSend(ctx, msg.Chat.ID, domain.DialogMedTimes, draft, text, rows)
}

func mwAddTime(draft *wizardDraft, text string) string {
	texts := messages.WizardRU()

	clock, dose, err := domain.ParseTimeAndDose(text)
	if err != nil {
		if errors.Is(err, domain.ErrDoseTooLong) {
			return texts.DoseTooLong
		}

		return texts.BadTime
	}

	if len(draft.Med.Times) >= domain.MaxIntakeTimesPerMed {
		return texts.TooManyTimes
	}

	for _, slot := range draft.Med.Times {
		if slot.Clock == clock {
			return texts.DupTime
		}
	}

	draft.Med.Times = append(draft.Med.Times, domain.MedicationTime{Clock: clock, Dose: dose})

	return ""
}

func (b *Bot) mwTimesStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if problem := mwAddTime(&draft, msg.Text); problem != "" {
		return b.sendPlain(ctx, msg.Chat.ID, problem)
	}

	text, rows := mwTimesScreen(draft)

	return b.mwAdvanceSend(ctx, msg.Chat.ID, domain.DialogMedTimes, draft, text, rows)
}

func (b *Bot) mwDaysStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	text, rows := mwDaysScreen(draft)

	return b.sendInline(ctx, msg.Chat.ID, text, rows)
}

func (b *Bot) mwStartStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	date, err := domain.ParseLocalDateRU(msg.Text)
	if err != nil {
		return b.sendPlain(ctx, msg.Chat.ID, messages.WizardRU().BadDate)
	}

	draft.Med.StartDate = &date
	text, rows := mwEndScreen(draft)

	return b.mwAdvanceSend(ctx, msg.Chat.ID, domain.DialogMedEndDate, draft, text, rows)
}

func (b *Bot) mwToday(ctx context.Context, chatID int64) (domain.LocalDate, error) {
	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return domain.LocalDate{}, err
	}

	loc, err := b.location(user)
	if err != nil {
		return domain.LocalDate{}, err
	}

	return domain.LocalDateIn(b.now(), loc), nil
}

func (b *Bot) mwEndStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	texts := messages.WizardRU()

	date, err := domain.ParseLocalDateRU(msg.Text)
	if err != nil {
		return b.sendPlain(ctx, msg.Chat.ID, texts.BadDate)
	}

	if draft.Med.StartDate != nil && date.Compare(*draft.Med.StartDate) < 0 {
		return b.sendPlain(ctx, msg.Chat.ID, texts.DateOrder)
	}

	today, err := b.mwToday(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	if date.Compare(today) < 0 {
		return b.sendPlain(ctx, msg.Chat.ID, texts.DatePast)
	}

	draft.Med.EndDate = &date

	lead, err := b.mwLead(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	text, rows := mwLeadsScreen(draft, lead)

	return b.mwAdvanceSend(ctx, msg.Chat.ID, domain.DialogMedLeads, draft, text, rows)
}

func (b *Bot) mwLeadsStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	lead, err := b.mwLead(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	text, rows := mwLeadsScreen(draft, lead)

	return b.sendInline(ctx, msg.Chat.ID, text, rows)
}

func (b *Bot) mwCustomLeadsStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	leads, err := domain.ParseLeadList(msg.Text)
	if err != nil {
		return b.sendPlain(ctx, msg.Chat.ID, messages.WizardRU().BadLeads)
	}

	draft.Med.CustomLeads = leads

	lead, err := b.mwLead(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	text, rows := mwSummaryScreen(draft, lead)

	return b.mwAdvanceSend(ctx, msg.Chat.ID, domain.DialogMedSummary, draft, text, rows)
}

func (b *Bot) mwSummaryStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	lead, err := b.mwLead(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	text, rows := mwSummaryScreen(draft, lead)

	return b.sendInline(ctx, msg.Chat.ID, text, rows)
}

func (b *Bot) mwResumeStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	resume, err := b.mwResumeDraft(d)
	if err != nil {
		return err
	}

	texts := messages.WizardRU()

	date, err := domain.ParseLocalDateRU(msg.Text)
	if err != nil {
		return b.sendPlain(ctx, msg.Chat.ID, texts.BadDate)
	}

	today, err := b.mwToday(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	if date.Compare(today) < 0 {
		return b.sendPlain(ctx, msg.Chat.ID, texts.DatePast)
	}

	return b.mwCompleteResume(ctx, msg.Chat.ID, resume, &date)
}

func (b *Bot) mwWizardSkip(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State == domain.DialogMedNote {
		return b.mwSkipNote(ctx, chatID, messageID, d)
	}

	if d.State == domain.DialogMedStartDate {
		return b.mwSkipStart(ctx, chatID, messageID, d)
	}

	if d.State == domain.DialogMedEndDate {
		return b.mwSkipEnd(ctx, chatID, messageID, d)
	}

	if d.State == domain.DialogMedResumeEndDate {
		return b.mwSkipResume(ctx, q, chatID, d)
	}

	return b.stale(ctx, q.ID)
}

func (b *Bot) mwSkipNote(ctx context.Context, chatID int64, messageID int, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	draft.Med.Note = ""
	text, rows := mwTimesScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedTimes, draft, text, rows)
}

func (b *Bot) mwSkipStart(ctx context.Context, chatID int64, messageID int, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	draft.Med.StartDate = nil
	text, rows := mwEndScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedEndDate, draft, text, rows)
}

func (b *Bot) mwSkipEnd(ctx context.Context, chatID int64, messageID int, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	draft.Med.EndDate = nil

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwLeadsScreen(draft, lead)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedLeads, draft, text, rows)
}

func (b *Bot) mwSkipResume(ctx context.Context, q telego.CallbackQuery, chatID int64, d domain.Dialog) error {
	resume, err := b.mwResumeDraft(d)
	if err != nil {
		return err
	}

	if err := b.mwCompleteResume(ctx, chatID, resume, nil); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return b.stale(ctx, q.ID)
		}

		return err
	}

	return b.toast(ctx, q.ID, messages.WizardRU().ResumedToast)
}

func (b *Bot) mwWizardKeep(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State == domain.DialogMedName {
		return b.mwKeepName(ctx, q, chatID, messageID, d)
	}

	if d.State == domain.DialogMedNote {
		return b.mwKeepNote(ctx, q, chatID, messageID, d)
	}

	if d.State == domain.DialogMedStartDate {
		return b.mwKeepStart(ctx, q, chatID, messageID, d)
	}

	if d.State == domain.DialogMedEndDate {
		return b.mwKeepEnd(ctx, q, chatID, messageID, d)
	}

	if d.State == domain.DialogMedLeads {
		return b.mwKeepLeads(ctx, q, chatID, messageID, d)
	}

	return b.stale(ctx, q.ID)
}

func (b *Bot) mwKeepName(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	d domain.Dialog,
) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if !draft.Editing {
		return b.stale(ctx, q.ID)
	}

	text, rows := mwNoteScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedNote, draft, text, rows)
}

func (b *Bot) mwKeepNote(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	d domain.Dialog,
) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if !draft.Editing || draft.Med.Note == "" {
		return b.stale(ctx, q.ID)
	}

	text, rows := mwTimesScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedTimes, draft, text, rows)
}

func (b *Bot) mwKeepStart(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	d domain.Dialog,
) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if !draft.Editing || draft.Med.StartDate == nil {
		return b.stale(ctx, q.ID)
	}

	text, rows := mwEndScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedEndDate, draft, text, rows)
}

func (b *Bot) mwKeepEnd(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	d domain.Dialog,
) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if !draft.Editing || draft.Med.EndDate == nil {
		return b.stale(ctx, q.ID)
	}

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwLeadsScreen(draft, lead)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedLeads, draft, text, rows)
}

func (b *Bot) mwKeepLeads(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	d domain.Dialog,
) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if !draft.Editing || len(draft.Med.CustomLeads) == 0 {
		return b.stale(ctx, q.ID)
	}

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwSummaryScreen(draft, lead)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedSummary, draft, text, rows)
}

func (b *Bot) mwTimesDone(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedTimes {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if len(draft.Med.Times) == 0 {
		return b.toast(ctx, q.ID, messages.WizardRU().BadTime)
	}

	text, rows := mwDaysScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedDays, draft, text, rows)
}

func (b *Bot) mwTimeRemove(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	parts []string,
) error {
	position, ok := mwArg(parts)
	if !ok || position < 0 {
		return b.stale(ctx, q.ID)
	}

	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedTimes {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if position >= int64(len(draft.Med.Times)) {
		return b.stale(ctx, q.ID)
	}

	draft.Med.Times = append(draft.Med.Times[:position], draft.Med.Times[position+1:]...)
	text, rows := mwTimesScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedTimes, draft, text, rows)
}

func (b *Bot) mwDayToggle(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	messageID int,
	parts []string,
) error {
	index, ok := mwArg(parts)
	if !ok || index < 0 || index >= daysInWeek {
		return b.stale(ctx, q.ID)
	}

	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedDays {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	mask := mwEffectiveMask(draft).Toggle(mwWeekday(int(index)))
	draft.Med.WeekdayMask = mask
	draft.Med.DayPattern = domain.DayPatternWeekdays

	text, rows := mwDaysScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedDays, draft, text, rows)
}

func (b *Bot) mwDaysAll(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedDays {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	draft.Med.DayPattern = domain.DayPatternEveryDay
	draft.Med.WeekdayMask = 0

	text, rows := mwStartScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedStartDate, draft, text, rows)
}

func (b *Bot) mwDaysDone(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedDays {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if draft.Med.WeekdayMask.IsEmpty() {
		draft.Med.DayPattern = domain.DayPatternEveryDay
	} else {
		draft.Med.DayPattern = domain.DayPatternWeekdays
	}

	text, rows := mwStartScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedStartDate, draft, text, rows)
}

func (b *Bot) mwLeadDefault(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedLeads {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	draft.Med.CustomLeads = nil

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwSummaryScreen(draft, lead)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedSummary, draft, text, rows)
}

func (b *Bot) mwLeadCustom(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedLeads {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedLeadsCustom, draft, mwCustomLeadsScreen(), nil)
}

func (b *Bot) mwWizardRestart(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedSummary {
		return b.stale(ctx, q.ID)
	}

	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	text, rows := mwNameScreen(draft)

	return b.mwAdvanceEdit(ctx, chatID, messageID, domain.DialogMedName, draft, text, rows)
}

func (b *Bot) mwWizardAbort(ctx context.Context, q telego.CallbackQuery, chatID int64, _ int) error {
	allowed, err := b.dialogAllowed(ctx, chatID, mwWizardStates()...)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	return b.cancel(ctx, chatID)
}

func (b *Bot) mwWizardSave(ctx context.Context, q telego.CallbackQuery, chatID int64, _ int) error {
	d, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if d.State != domain.DialogMedSummary {
		return b.stale(ctx, q.ID)
	}

	return b.mwSaveWizard(ctx, q, chatID, d)
}

func (b *Bot) mwSaveWizard(ctx context.Context, q telego.CallbackQuery, chatID int64, d domain.Dialog) error {
	draft, err := b.mwDraft(d)
	if err != nil {
		return err
	}

	if draft.Editing {
		return b.mwSaveEdit(ctx, q, chatID, draft)
	}

	return b.mwSaveNew(ctx, q, chatID, draft)
}

func (b *Bot) mwSaveNew(ctx context.Context, q telego.CallbackQuery, chatID int64, draft wizardDraft) error {
	texts := messages.WizardRU()

	count, err := b.store.CountMedications(ctx, chatID)
	if err != nil {
		return err
	}

	if count >= domain.MaxMedicationsPerUser {
		return b.toast(ctx, q.ID, texts.LimitReached)
	}

	if _, err := b.store.CreateMedication(ctx, draft.Med, b.now()); err != nil {
		if errors.Is(err, domain.ErrLimitReached) {
			return b.toast(ctx, q.ID, texts.LimitReached)
		}

		return err
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	b.trigger()

	return b.sendMenu(ctx, chatID, texts.SavedNew)
}

func (b *Bot) mwSaveEdit(ctx context.Context, q telego.CallbackQuery, chatID int64, draft wizardDraft) error {
	if _, err := b.store.GetMedication(ctx, chatID, draft.Med.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return b.stale(ctx, q.ID)
		}

		return err
	}

	if _, err := b.store.UpdateMedication(ctx, draft.Med, b.now()); err != nil {
		return err
	}

	ids, err := b.store.ResetFutureScheduleByMedication(ctx, chatID, draft.Med.ID, b.now())
	if err != nil {
		return err
	}

	if err := b.redrawReminders(ctx, ids); err != nil {
		return err
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	b.trigger()

	return b.sendMenu(ctx, chatID, messages.WizardRU().SavedEdit)
}

func (b *Bot) mwCompleteResume(ctx context.Context, chatID int64, resume resumeDraft, endDate *domain.LocalDate) error {
	med, err := b.store.ResumeMedication(ctx, chatID, resume.MedID, endDate, b.now())
	if err != nil {
		return err
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	b.trigger()

	lead, err := b.mwLead(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows := mwCardScreen(med, lead)

	return b.edit(ctx, chatID, resume.MessageID, text, rows)
}
