package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
)

const (
	reminderKindOK        = "ok"
	reminderKindAll       = "all"
	reminderKindSkip      = "skp"
	reminderKindSnooze    = "snz"
	reminderKindSnoozeFor = "sd"
	reminderKindBack      = "bk"
)

func (b *Bot) ReminderRoutes() Routes {
	return Routes{
		Callbacks: map[string]CallbackFunc{
			messages.PrefixReminder: b.reminderCallback,
		},
	}
}

func (b *Bot) reminderCallback(
	ctx context.Context,
	q telego.CallbackQuery,
	chatID int64,
	_ int,
) error {
	texts := messages.ReminderRU()

	action, err := messages.ParseReminder(q.Data)
	if err != nil {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	msg, err := b.store.GetReminderMessage(ctx, action.MsgID)
	if errors.Is(err, domain.ErrNotFound) {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	if err != nil {
		return err
	}

	if msg.ChatID != chatID || msg.TelegramMessageID == 0 {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	switch action.Kind {
	case reminderKindOK:
		return b.reminderConfirm(ctx, q, texts, msg, action.Arg)
	case reminderKindAll:
		return b.reminderCloseOpen(ctx, q, texts, msg, domain.IntakeTaken, texts.ToastAllTaken)
	case reminderKindSkip:
		return b.reminderCloseOpen(ctx, q, texts, msg, domain.IntakeSkipped, texts.ToastSkipped)
	case reminderKindSnooze:
		return b.reminderSnooze(ctx, q, texts, msg)
	case reminderKindSnoozeFor:
		return b.reminderPostpone(ctx, q, texts, msg, action.Arg)
	case reminderKindBack:
		return b.reminderBack(ctx, q, texts, msg)
	default:
		return b.toast(ctx, q.ID, texts.ToastStale)
	}
}

func (b *Bot) reminderConfirm(
	ctx context.Context,
	q telego.CallbackQuery,
	texts messages.ReminderTexts,
	msg domain.ReminderMessage,
	intakeID int64,
) error {
	if !rcHasIntake(msg, intakeID) {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	intake, err := b.store.GetIntake(ctx, intakeID)
	if errors.Is(err, domain.ErrNotFound) {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	if err != nil {
		return err
	}

	if intake.ChatID != msg.ChatID {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	if intake.Status == domain.IntakeTaken {
		return b.toast(ctx, q.ID, texts.ToastAlready)
	}

	if intake.Status == domain.IntakeSkipped {
		return b.toast(ctx, q.ID, texts.ToastClosed)
	}

	if _, err := b.store.CloseIntake(ctx, msg.ChatID, intakeID, domain.IntakeTaken, b.now()); err != nil {
		return err
	}

	if err := b.rcRedraw(ctx, []int64{intakeID}); err != nil {
		return err
	}

	return b.toast(ctx, q.ID, texts.ToastTaken)
}

func (b *Bot) reminderCloseOpen(
	ctx context.Context,
	q telego.CallbackQuery,
	texts messages.ReminderTexts,
	msg domain.ReminderMessage,
	to domain.IntakeStatus,
	toast string,
) error {
	open := msg.OpenItems()
	if len(open) == 0 {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	ids := rcIntakeIDs(open)
	now := b.now()

	for _, id := range ids {
		if _, err := b.store.CloseIntake(ctx, msg.ChatID, id, to, now); err != nil {
			return err
		}
	}

	if err := b.rcRedraw(ctx, ids); err != nil {
		return err
	}

	return b.toast(ctx, q.ID, toast)
}

func (b *Bot) reminderSnooze(
	ctx context.Context,
	q telego.CallbackQuery,
	texts messages.ReminderTexts,
	msg domain.ReminderMessage,
) error {
	if len(msg.OpenItems()) == 0 {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	text, err := b.rcRender(ctx, msg, texts)
	if err != nil {
		return err
	}

	if err := b.edit(ctx, msg.ChatID, msg.TelegramMessageID, text, texts.SnoozeButtons(msg.ID)); err != nil {
		return err
	}

	return b.toast(ctx, q.ID, "")
}

func (b *Bot) reminderPostpone(
	ctx context.Context,
	q telego.CallbackQuery,
	texts messages.ReminderTexts,
	msg domain.ReminderMessage,
	minutes int64,
) error {
	open := msg.OpenItems()
	if len(open) == 0 {
		return b.toast(ctx, q.ID, texts.ToastStale)
	}

	now := b.now()
	err := b.store.CreateSnooze(ctx, storage.Snooze{
		ChatID:    msg.ChatID,
		IntakeIDs: rcIntakeIDs(open),
		FireAt:    now.Add(time.Duration(minutes) * time.Minute),
		Now:       now,
	})
	if err != nil {
		return err
	}

	text, err := b.rcRender(ctx, msg, texts)
	if err != nil {
		return err
	}

	if err := b.edit(ctx, msg.ChatID, msg.TelegramMessageID, text, rcConfirmRows(texts, msg)); err != nil {
		return err
	}

	return b.toast(ctx, q.ID, fmt.Sprintf(texts.ToastSnoozed, messages.FormatInRU(int(minutes))))
}

func (b *Bot) reminderBack(
	ctx context.Context,
	q telego.CallbackQuery,
	texts messages.ReminderTexts,
	msg domain.ReminderMessage,
) error {
	text, err := b.rcRender(ctx, msg, texts)
	if err != nil {
		return err
	}

	if err := b.edit(ctx, msg.ChatID, msg.TelegramMessageID, text, texts.Buttons(msg)); err != nil {
		return err
	}

	return b.toast(ctx, q.ID, "")
}

func (b *Bot) rcRender(
	ctx context.Context,
	msg domain.ReminderMessage,
	texts messages.ReminderTexts,
) (string, error) {
	user, err := b.store.GetUser(ctx, msg.ChatID)
	if err != nil {
		return "", err
	}

	loc, err := b.location(user)
	if err != nil {
		return "", err
	}

	return texts.Render(msg, loc), nil
}

func (b *Bot) rcRedraw(ctx context.Context, intakeIDs []int64) error {
	messageIDs, err := b.store.MessagesWithIntakes(ctx, intakeIDs)
	if err != nil {
		return err
	}

	return b.redrawReminders(ctx, messageIDs)
}

func rcConfirmRows(texts messages.ReminderTexts, msg domain.ReminderMessage) [][]domain.Button {
	var rows [][]domain.Button

	for _, item := range msg.Items {
		if item.IntakeStatus.IsOpen() || item.IntakeStatus == domain.IntakeMissed {
			rows = append(rows, []domain.Button{{
				Text:         fmt.Sprintf(texts.Confirm, item.MedName),
				CallbackData: messages.CBReminderOK(msg.ID, item.IntakeID),
			}})
		}
	}

	return rows
}

func rcHasIntake(msg domain.ReminderMessage, intakeID int64) bool {
	for _, item := range msg.Items {
		if item.IntakeID == intakeID {
			return true
		}
	}

	return false
}

func rcIntakeIDs(items []domain.ReminderMessageItem) []int64 {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.IntakeID)
	}

	return ids
}
