package bot

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/tz"
)

const (
	clockLayout    = "15:04"
	blockSeparator = "\n\n"
	lineSeparator  = "\n"
	historyDays    = 7
	historyBlocks  = 2

	callbackResetOpen = "open"
	callbackResetYes  = "yes"
	callbackResetNo   = "no"
)

func (b *Bot) now() time.Time {
	return b.nowFn()
}

func (b *Bot) sendMenu(ctx context.Context, chatID int64, text string) error {
	_, err := b.sender.SendWithMenu(ctx, chatID, text, messages.MenuKeyboard())

	return err
}

func (b *Bot) sendInline(ctx context.Context, chatID int64, text string, rows [][]domain.Button) error {
	_, err := b.sender.Send(ctx, chatID, text, rows)

	return err
}

func (b *Bot) sendPlain(ctx context.Context, chatID int64, text string) error {
	_, err := b.sender.Send(ctx, chatID, text, nil)

	return err
}

func (b *Bot) edit(ctx context.Context, chatID int64, messageID int, text string, rows [][]domain.Button) error {
	return b.sender.Edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) toast(ctx context.Context, callbackID, text string) error {
	if err := b.sender.AnswerCallback(ctx, callbackID, text); err != nil {
		return err
	}

	if answered, ok := ctx.Value(answeredCallbackKey{}).(*bool); ok {
		*answered = true
	}

	return nil
}

func (b *Bot) location(user domain.User) (*time.Location, error) {
	return tz.LoadLocation(user.Timezone)
}

func (b *Bot) saveDialog(ctx context.Context, chatID int64, state domain.DialogState, payload string) error {
	dialog, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	dialog.State = state
	dialog.Payload = payload

	return b.store.SaveDialog(ctx, dialog, b.now())
}

func (b *Bot) clearDialog(ctx context.Context, chatID int64) error {
	return b.store.DeleteDialog(ctx, chatID)
}

func (b *Bot) trigger() {
	if b.triggerFn != nil {
		b.triggerFn()
	}
}

func (b *Bot) redrawReminders(ctx context.Context, msgIDs []int64) error {
	texts := messages.ReminderRU()

	for _, id := range msgIDs {
		msg, err := b.store.GetReminderMessage(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}

		if err != nil {
			return err
		}

		if msg.TelegramMessageID == 0 {
			continue
		}

		if err := b.redrawReminder(ctx, msg, texts); err != nil {
			return err
		}
	}

	return nil
}

func (b *Bot) redrawReminder(ctx context.Context, msg domain.ReminderMessage, texts messages.ReminderTexts) error {
	user, err := b.store.GetUser(ctx, msg.ChatID)
	if err != nil {
		return err
	}

	loc, err := b.location(user)
	if err != nil {
		return err
	}

	return b.edit(ctx, msg.ChatID, msg.TelegramMessageID, texts.Render(msg, loc), texts.Buttons(msg))
}

func (b *Bot) start(ctx context.Context, msg telego.Message) error {
	return b.sendMenu(ctx, msg.Chat.ID, b.texts.Greeting)
}

func (b *Bot) help(ctx context.Context, msg telego.Message) error {
	return b.sendMenu(ctx, msg.Chat.ID, b.texts.Help)
}

func (b *Bot) privacy(ctx context.Context, msg telego.Message) error {
	return b.sendMenu(ctx, msg.Chat.ID, b.texts.Privacy)
}

func (b *Bot) cancel(ctx context.Context, chatID int64) error {
	dialog, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return err
	}

	if dialog.State == domain.DialogIdle {
		return b.sendMenu(ctx, chatID, b.texts.CancelNothing)
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	return b.sendMenu(ctx, chatID, b.texts.CancelDone)
}

func (b *Bot) settings(ctx context.Context, msg telego.Message) error {
	user, err := b.store.GetUser(ctx, msg.Chat.ID)
	if err != nil {
		return err
	}

	text, rows, err := b.settingsView(user)
	if err != nil {
		return err
	}

	return b.sendInline(ctx, msg.Chat.ID, text, rows)
}

func (b *Bot) settingsView(user domain.User) (string, [][]domain.Button, error) {
	loc, err := b.location(user)
	if err != nil {
		return "", nil, err
	}

	city := user.Timezone
	if entry, ok := tz.ByZoneID(user.Timezone); ok {
		city = entry.CityRU
	}

	lead := messages.FormatLeadRU(user.DefaultLeadMinutes)
	lines := []string{
		b.texts.SettingsTitle,
		fmt.Sprintf(b.texts.SettingsZoneFmt, city),
		fmt.Sprintf(b.texts.SettingsNowFmt, b.now().In(loc).Format(clockLayout)),
		fmt.Sprintf(b.texts.SettingsLeadFmt, lead),
	}
	rows := [][]domain.Button{
		{{Text: b.texts.SettingsZoneButton, CallbackData: messages.CBSettingsZone()}},
		{{Text: fmt.Sprintf(b.texts.SettingsLeadFmt, lead), CallbackData: messages.CBSettingsLead()}},
		{{Text: b.texts.SettingsResetButton, CallbackData: resetOpenCallback()}},
	}

	return strings.Join(lines, lineSeparator), rows, nil
}

func (b *Bot) history(ctx context.Context, msg telego.Message) error {
	chatID := msg.Chat.ID

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	loc, err := b.location(user)
	if err != nil {
		return err
	}

	today := domain.LocalDateIn(b.now(), loc)
	from := today.AddDays(1 - historyDays)

	entries, err := b.store.History(ctx, chatID, from, today)
	if err != nil {
		return err
	}

	if len(entries) == 0 {
		return b.sendMenu(ctx, chatID, b.texts.HistoryEmpty)
	}

	stats, err := b.store.Adherence(ctx, chatID, from, today)
	if err != nil {
		return err
	}

	return b.sendHistory(ctx, chatID, b.historyText(entries, stats))
}

func (b *Bot) historyText(entries []domain.DayHistoryEntry, stats []domain.AdherenceStat) string {
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(
			lines,
			fmt.Sprintf(b.texts.HistoryLineFmt, entry.Clock.String(), entry.MedName, b.outcome(entry)),
		)
	}

	blocks := make([]string, 0, historyBlocks)
	blocks = append(blocks, b.texts.HistoryTitle, strings.Join(lines, lineSeparator))

	if len(stats) > 0 {
		adherence := make([]string, 0, len(stats))
		for _, stat := range stats {
			adherence = append(
				adherence,
				fmt.Sprintf(b.texts.AdherenceFmt, stat.MedName, stat.Percent(), stat.Taken, stat.Due),
			)
		}

		blocks = append(blocks, b.texts.AdherenceTitle, strings.Join(adherence, lineSeparator))
	}

	return strings.Join(blocks, blockSeparator)
}

func (b *Bot) outcome(entry domain.DayHistoryEntry) string {
	switch {
	case entry.Status == domain.IntakeTaken && entry.TakenLate:
		return b.texts.OutcomeTakenLate
	case entry.Status == domain.IntakeTaken:
		return b.texts.OutcomeTaken
	case entry.Status == domain.IntakeSkipped:
		return b.texts.OutcomeSkipped
	default:
		return b.texts.OutcomeMissed
	}
}

func (b *Bot) reset(ctx context.Context, msg telego.Message) error {
	chatID := msg.Chat.ID

	if err := b.saveDialog(ctx, chatID, domain.DialogResetConfirm, ""); err != nil {
		return err
	}

	return b.sendInline(ctx, chatID, b.texts.ResetPrompt, b.resetRows())
}

func (b *Bot) resetRows() [][]domain.Button {
	return [][]domain.Button{{
		{Text: b.texts.ResetYes, CallbackData: messages.CBResetYes()},
		{Text: b.texts.Cancel, CallbackData: messages.CBResetNo()},
	}}
}

func (b *Bot) resetCallback(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	parts := messages.Parts(q.Data)
	if len(parts) != 1 {
		return b.stale(ctx, q.ID)
	}

	switch parts[0] {
	case callbackResetOpen:
		return b.openReset(ctx, q, chatID, messageID)
	case callbackResetYes:
		return b.deleteEverything(ctx, q, chatID, messageID)
	case callbackResetNo:
		return b.keepEverything(ctx, q, chatID)
	default:
		return b.stale(ctx, q.ID)
	}
}

func (b *Bot) openReset(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle, domain.DialogResetConfirm)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.saveDialog(ctx, chatID, domain.DialogResetConfirm, ""); err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, b.texts.ResetPrompt, b.resetRows())
}

func (b *Bot) deleteEverything(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogResetConfirm)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.store.DeleteUserData(ctx, chatID); err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, b.texts.ResetDone, nil)
}

func (b *Bot) keepEverything(ctx context.Context, q telego.CallbackQuery, chatID int64) error {
	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogResetConfirm)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	return b.sendMenu(ctx, chatID, b.texts.CancelDone)
}

func (b *Bot) resetConfirmStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	return b.sendInline(ctx, msg.Chat.ID, b.texts.ResetPrompt, b.resetRows())
}

func (b *Bot) dialogAllowed(ctx context.Context, chatID int64, states ...domain.DialogState) (bool, error) {
	dialog, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return false, err
	}

	if slices.Contains(states, dialog.State) {
		return true, nil
	}

	return false, nil
}

func resetOpenCallback() string {
	return messages.PrefixReset + callbackResetOpen
}

func coreRoutes(b *Bot) Routes {
	return Routes{
		Callbacks: map[string]CallbackFunc{
			messages.PrefixOnboard:  b.onboardCallback,
			messages.PrefixSettings: b.settingsCallback,
			messages.PrefixReset:    b.resetCallback,
		},
		DialogSteps: coreSteps(b),
		Commands: map[string]MessageFunc{
			"start":    b.start,
			"help":     b.help,
			"settings": b.settings,
			"history":  b.history,
			"reset":    b.reset,
			"privacy":  b.privacy,
		},
	}
}

func coreSteps(b *Bot) map[domain.DialogState]StepFunc {
	steps := make(map[domain.DialogState]StepFunc)
	steps[domain.DialogResetConfirm] = b.resetConfirmStep
	steps[domain.DialogOnboardTZ] = b.onboardZoneStep
	steps[domain.DialogOnboardTZSearch] = b.onboardSearchStep
	steps[domain.DialogOnboardTZConfirm] = b.onboardConfirmStep
	steps[domain.DialogOnboardLead] = b.onboardLeadStep
	steps[domain.DialogSettingsTZ] = b.settingsZoneStep
	steps[domain.DialogSettingsTZSearch] = b.settingsSearchStep
	steps[domain.DialogSettingsTZConfirm] = b.settingsConfirmStep
	steps[domain.DialogSettingsLead] = b.settingsLeadStep

	return steps
}
