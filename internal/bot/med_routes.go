package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

const (
	commandNew  = "new"
	commandList = "list"

	callbackMedView      = "v"
	callbackMedEdit      = "e"
	callbackMedPause     = "p"
	callbackMedUnpause   = "u"
	callbackMedCancel    = "c"
	callbackMedCancelYes = "cx"
	callbackMedResume    = "r"
	callbackMedList      = "l"
	callbackMedArchive   = "a"

	callbackWizardSkip        = "skip"
	callbackWizardKeep        = "keep"
	callbackWizardTimesDone   = "td"
	callbackWizardTimeRemove  = "tr"
	callbackWizardDayToggle   = "dt"
	callbackWizardDaysAll     = "da"
	callbackWizardDaysDone    = "dd"
	callbackWizardLeadDefault = "ld"
	callbackWizardLeadCustom  = "lc"
	callbackWizardSave        = "sv"
	callbackWizardRestart     = "rs"
	callbackWizardAbort       = "ab"

	callbackArgParts = 2
	daysInWeek       = 7
)

type wizardDraft struct {
	Med     domain.Medication `json:"med"`
	Editing bool              `json:"editing"`
}

type wizardPayload struct {
	Med     medicationPayload `json:"med"`
	Editing bool              `json:"editing"`
}

type medicationPayload struct {
	StartDate   *string                 `json:"start_date,omitempty"`
	EndDate     *string                 `json:"end_date,omitempty"`
	Name        string                  `json:"name"`
	Note        string                  `json:"note"`
	DayPattern  domain.DayPatternKind   `json:"day_pattern"`
	Status      domain.MedicationStatus `json:"status"`
	Times       []timePayload           `json:"times"`
	CustomLeads []int                   `json:"custom_leads"`
	ID          int64                   `json:"id"`
	ChatID      int64                   `json:"chat_id"`
	WeekdayMask domain.WeekdayMask      `json:"weekday_mask"`
}

type timePayload struct {
	Clock string `json:"clock"`
	Dose  string `json:"dose"`
}

type resumeDraft struct {
	MedID     int64 `json:"med_id"`
	MessageID int   `json:"message_id"`
}

func (b *Bot) MedRoutes() Routes {
	return Routes{
		Callbacks: map[string]CallbackFunc{
			messages.PrefixMed:    b.medCallback,
			messages.PrefixWizard: b.wizardCallback,
		},
		DialogSteps: b.medSteps(),
		Commands: map[string]MessageFunc{
			commandNew:  b.mwNewMedication,
			commandList: b.mwListCommand,
		},
	}
}

func (b *Bot) medCallback(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	parts := messages.Parts(q.Data)
	if len(parts) == 0 {
		return b.stale(ctx, q.ID)
	}

	switch parts[0] {
	case callbackMedView:
		return b.mwShowCard(ctx, q, chatID, messageID, parts)
	case callbackMedEdit:
		return b.mwStartEdit(ctx, q, chatID, messageID, parts)
	case callbackMedPause:
		return b.mwPause(ctx, q, chatID, messageID, parts)
	case callbackMedUnpause:
		return b.mwUnpause(ctx, q, chatID, messageID, parts)
	case callbackMedCancel:
		return b.mwCancelPrompt(ctx, q, chatID, messageID, parts)
	case callbackMedCancelYes:
		return b.mwCancelCourse(ctx, q, chatID, messageID, parts)
	case callbackMedResume:
		return b.mwResumePrompt(ctx, q, chatID, messageID, parts)
	case callbackMedList:
		return b.mwListPage(ctx, q, chatID, messageID, parts)
	case callbackMedArchive:
		return b.mwArchivePage(ctx, q, chatID, messageID, parts)
	default:
		return b.stale(ctx, q.ID)
	}
}

func (b *Bot) wizardCallback(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	parts := messages.Parts(q.Data)
	if len(parts) == 0 {
		return b.stale(ctx, q.ID)
	}

	switch parts[0] {
	case callbackWizardSkip:
		return b.mwWizardSkip(ctx, q, chatID, messageID)
	case callbackWizardKeep:
		return b.mwWizardKeep(ctx, q, chatID, messageID)
	case callbackWizardTimesDone:
		return b.mwTimesDone(ctx, q, chatID, messageID)
	case callbackWizardTimeRemove:
		return b.mwTimeRemove(ctx, q, chatID, messageID, parts)
	case callbackWizardDayToggle:
		return b.mwDayToggle(ctx, q, chatID, messageID, parts)
	case callbackWizardDaysAll:
		return b.mwDaysAll(ctx, q, chatID, messageID)
	case callbackWizardDaysDone:
		return b.mwDaysDone(ctx, q, chatID, messageID)
	case callbackWizardLeadDefault:
		return b.mwLeadDefault(ctx, q, chatID, messageID)
	case callbackWizardLeadCustom:
		return b.mwLeadCustom(ctx, q, chatID, messageID)
	case callbackWizardSave:
		return b.mwWizardSave(ctx, q, chatID, messageID)
	case callbackWizardRestart:
		return b.mwWizardRestart(ctx, q, chatID, messageID)
	case callbackWizardAbort:
		return b.mwWizardAbort(ctx, q, chatID, messageID)
	default:
		return b.stale(ctx, q.ID)
	}
}

func (b *Bot) mwNewMedication(ctx context.Context, msg telego.Message) error {
	chatID := msg.Chat.ID

	count, err := b.store.CountMedications(ctx, chatID)
	if err != nil {
		return err
	}

	texts := messages.WizardRU()
	if count >= domain.MaxMedicationsPerUser {
		return b.sendMenu(ctx, chatID, texts.LimitReached)
	}

	draft := wizardDraft{Med: domain.Medication{ChatID: chatID}}
	text, rows := mwNameScreen(draft)

	if err := b.mwSaveDraft(ctx, chatID, domain.DialogMedName, draft); err != nil {
		return err
	}

	return b.sendInline(ctx, chatID, text, rows)
}

func (b *Bot) mwDraft(d domain.Dialog) (wizardDraft, error) {
	if d.Payload == "" {
		return wizardDraft{}, nil
	}

	return mwDecodeDraft(d.Payload)
}

func mwEncodeDraft(draft wizardDraft) (string, error) {
	payload := wizardPayload{Med: mwEncodeMedication(draft.Med), Editing: draft.Editing}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode wizard draft: %w", err)
	}

	return string(encoded), nil
}

func mwDecodeDraft(encoded string) (wizardDraft, error) {
	var payload wizardPayload

	if err := json.Unmarshal([]byte(encoded), &payload); err != nil {
		return wizardDraft{}, fmt.Errorf("decode wizard draft: %w", err)
	}

	med, err := mwDecodeMedication(payload.Med)
	if err != nil {
		return wizardDraft{}, err
	}

	return wizardDraft{Med: med, Editing: payload.Editing}, nil
}

func mwEncodeMedication(med domain.Medication) medicationPayload {
	payload := medicationPayload{
		Name:        med.Name,
		Note:        med.Note,
		DayPattern:  med.DayPattern,
		Status:      med.Status,
		CustomLeads: med.CustomLeads,
		ID:          med.ID,
		ChatID:      med.ChatID,
		WeekdayMask: med.WeekdayMask,
		Times:       make([]timePayload, 0, len(med.Times)),
	}

	if med.StartDate != nil {
		start := med.StartDate.String()
		payload.StartDate = &start
	}

	if med.EndDate != nil {
		end := med.EndDate.String()
		payload.EndDate = &end
	}

	for _, slot := range med.Times {
		payload.Times = append(payload.Times, timePayload{Clock: slot.Clock.String(), Dose: slot.Dose})
	}

	return payload
}

func mwDecodeMedication(payload medicationPayload) (domain.Medication, error) {
	med := domain.Medication{
		Name:        payload.Name,
		Note:        payload.Note,
		DayPattern:  payload.DayPattern,
		Status:      payload.Status,
		CustomLeads: payload.CustomLeads,
		ID:          payload.ID,
		ChatID:      payload.ChatID,
		WeekdayMask: payload.WeekdayMask,
		Times:       make([]domain.MedicationTime, 0, len(payload.Times)),
	}

	if payload.StartDate != nil {
		start, err := domain.ParseLocalDateISO(*payload.StartDate)
		if err != nil {
			return domain.Medication{}, fmt.Errorf("decode wizard start date: %w", err)
		}

		med.StartDate = &start
	}

	if payload.EndDate != nil {
		end, err := domain.ParseLocalDateISO(*payload.EndDate)
		if err != nil {
			return domain.Medication{}, fmt.Errorf("decode wizard end date: %w", err)
		}

		med.EndDate = &end
	}

	for _, slot := range payload.Times {
		clock, err := domain.ParseClock(slot.Clock)
		if err != nil {
			return domain.Medication{}, fmt.Errorf("decode wizard time: %w", err)
		}

		med.Times = append(med.Times, domain.MedicationTime{Clock: clock, Dose: slot.Dose})
	}

	return med, nil
}

func (b *Bot) mwResumeDraft(d domain.Dialog) (resumeDraft, error) {
	var draft resumeDraft

	if err := json.Unmarshal([]byte(d.Payload), &draft); err != nil {
		return resumeDraft{}, fmt.Errorf("decode resume draft: %w", err)
	}

	return draft, nil
}

func (b *Bot) mwSaveDraft(ctx context.Context, chatID int64, state domain.DialogState, draft wizardDraft) error {
	encoded, err := mwEncodeDraft(draft)
	if err != nil {
		return err
	}

	return b.saveDialog(ctx, chatID, state, encoded)
}

func (b *Bot) mwLead(ctx context.Context, chatID int64) (int, error) {
	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return 0, err
	}

	return user.DefaultLeadMinutes, nil
}

func mwWizardStates() []domain.DialogState {
	return []domain.DialogState{
		domain.DialogMedName,
		domain.DialogMedNote,
		domain.DialogMedTimes,
		domain.DialogMedDays,
		domain.DialogMedStartDate,
		domain.DialogMedEndDate,
		domain.DialogMedLeads,
		domain.DialogMedLeadsCustom,
		domain.DialogMedSummary,
		domain.DialogMedResumeEndDate,
	}
}

func mwArg(parts []string) (int64, bool) {
	if len(parts) != callbackArgParts {
		return 0, false
	}

	value, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, false
	}

	return value, true
}

func mwWeekday(index int) time.Weekday {
	return time.Weekday((index + 1) % daysInWeek)
}
