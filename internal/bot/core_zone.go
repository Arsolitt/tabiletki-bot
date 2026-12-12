package bot

import (
	"context"
	"fmt"
	"strconv"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/tz"
)

const (
	callbackZone        = "tz"
	callbackZoneConfirm = "tzc"
	callbackZoneSearch  = "tzs"
	callbackZoneBack    = "tzb"
	callbackLead        = "ld"
	callbackHome        = "home"

	zoneSearchLimit    = 8
	leadRowSize        = 2
	leadShortMinutes   = 5
	leadQuarter        = 15
	leadHalfHour       = 30
	leadHourMinutes    = 60
	zoneCallbackParts  = 2
	leadCallbackParts  = 2
	singleCallbackPart = 1
)

type zoneFlow struct {
	pick         func(zone string) string
	confirm      func(zone string) string
	search       func() string
	back         func() string
	lead         func(minutes int) string
	home         func() string
	start        domain.DialogState
	searchState  domain.DialogState
	confirmState domain.DialogState
	leadState    domain.DialogState
}

func onboardFlow() zoneFlow {
	return zoneFlow{
		pick:         messages.CBOnboardZone,
		confirm:      messages.CBOnboardZoneConfirm,
		search:       messages.CBOnboardZoneSearch,
		back:         messages.CBOnboardZoneBack,
		lead:         messages.CBOnboardLead,
		start:        domain.DialogOnboardTZ,
		searchState:  domain.DialogOnboardTZSearch,
		confirmState: domain.DialogOnboardTZConfirm,
		leadState:    domain.DialogOnboardLead,
	}
}

func settingsFlow() zoneFlow {
	return zoneFlow{
		pick:         messages.CBSettingsZonePick,
		confirm:      messages.CBSettingsZoneConfirm,
		search:       messages.CBSettingsZoneSearch,
		back:         messages.CBSettingsZoneBack,
		lead:         messages.CBSettingsLeadPick,
		home:         messages.CBSettingsHome,
		start:        domain.DialogSettingsTZ,
		searchState:  domain.DialogSettingsTZSearch,
		confirmState: domain.DialogSettingsTZConfirm,
		leadState:    domain.DialogSettingsLead,
	}
}

func leadChoices() []int {
	return []int{leadShortMinutes, leadQuarter, leadHalfHour, leadHourMinutes}
}

func (b *Bot) onboardCallback(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int,
) error {
	flow := onboardFlow()
	parts := messages.Parts(q.Data)
	if len(parts) == 0 {
		return b.stale(ctx, q.ID)
	}

	switch parts[0] {
	case callbackZoneSearch:
		return b.openZoneSearch(ctx, q, chatID, messageID, flow)
	case callbackZone:
		return b.pickZone(ctx, q, chatID, messageID, flow, parts)
	case callbackZoneConfirm:
		return b.saveOnboardZone(ctx, q, chatID, flow, parts)
	case callbackZoneBack:
		return b.backToZones(ctx, q, chatID, messageID, flow)
	case callbackLead:
		return b.saveOnboardLead(ctx, q, chatID, flow, parts)
	default:
		return b.stale(ctx, q.ID)
	}
}

func (b *Bot) settingsCallback(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int,
) error {
	flow := settingsFlow()
	parts := messages.Parts(q.Data)
	if len(parts) == 0 {
		return b.stale(ctx, q.ID)
	}

	switch {
	case parts[0] == callbackZone && len(parts) == singleCallbackPart:
		return b.openSettingsZone(ctx, q, chatID, messageID, flow)
	case parts[0] == callbackZone:
		return b.pickZone(ctx, q, chatID, messageID, flow, parts)
	case parts[0] == callbackZoneConfirm:
		return b.saveSettingsZone(ctx, q, chatID, messageID, flow, parts)
	case parts[0] == callbackZoneSearch:
		return b.openZoneSearch(ctx, q, chatID, messageID, flow)
	case parts[0] == callbackZoneBack:
		return b.backToZones(ctx, q, chatID, messageID, flow)
	case parts[0] == callbackLead && len(parts) == singleCallbackPart:
		return b.openSettingsLead(ctx, q, chatID, messageID, flow)
	case parts[0] == callbackLead:
		return b.saveSettingsLead(ctx, q, chatID, messageID, flow, parts)
	case parts[0] == callbackHome:
		return b.settingsHome(ctx, q, chatID, messageID)
	default:
		return b.stale(ctx, q.ID)
	}
}

func (b *Bot) openZoneSearch(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow,
) error {
	allowed, err := b.dialogAllowed(ctx, chatID, flow.start)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.saveDialog(ctx, chatID, flow.searchState, ""); err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, b.texts.ZoneSearchPrompt, nil)
}

func (b *Bot) openSettingsZone(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow,
) error {
	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.saveDialog(ctx, chatID, flow.start, ""); err != nil {
		return err
	}

	rows, err := b.zoneRows(flow)
	if err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, b.texts.ZonePrompt, rows)
}

func (b *Bot) openSettingsLead(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow,
) error {
	allowed, err := b.dialogAllowed(ctx, chatID, domain.DialogIdle)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.saveDialog(ctx, chatID, flow.leadState, ""); err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, b.texts.LeadPrompt, b.leadRows(flow))
}

func (b *Bot) pickZone(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow, parts []string,
) error {
	zone, ok := zoneFromParts(parts)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	entry, ok := tz.ByZoneID(zone)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, flow.start, flow.searchState)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.saveDialog(ctx, chatID, flow.confirmState, zone); err != nil {
		return err
	}

	clock, err := tz.FormatLocalClock(zone, b.now())
	if err != nil {
		return err
	}

	text := fmt.Sprintf(b.texts.ZoneConfirmFmt, entry.CityRU, clock)
	rows := [][]domain.Button{{
		{Text: b.texts.YesRight, CallbackData: flow.confirm(zone)},
		{Text: b.texts.ChooseOther, CallbackData: flow.back()},
	}}

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) backToZones(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow,
) error {
	allowed, err := b.dialogAllowed(ctx, chatID, flow.start, flow.searchState, flow.confirmState)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.resetDialog(ctx, chatID, flow.start); err != nil {
		return err
	}

	rows, err := b.zoneRows(flow)
	if err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, b.texts.ZonePrompt, rows)
}

func (b *Bot) saveOnboardZone(
	ctx context.Context, q telego.CallbackQuery, chatID int64, flow zoneFlow, parts []string,
) error {
	zone, ok := zoneFromParts(parts)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	if _, ok := tz.ByZoneID(zone); !ok {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, flow.confirmState)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	if err := b.store.UpdateUserSettings(ctx, chatID, zone, user.DefaultLeadMinutes, b.now()); err != nil {
		return err
	}

	if err := b.saveDialog(ctx, chatID, flow.leadState, ""); err != nil {
		return err
	}

	return b.sendInline(ctx, chatID, b.texts.LeadPrompt, b.leadRows(flow))
}

func (b *Bot) saveOnboardLead(
	ctx context.Context, q telego.CallbackQuery, chatID int64, flow zoneFlow, parts []string,
) error {
	minutes, ok := leadFromParts(parts)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, flow.leadState)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	if err := b.store.UpdateUserSettings(ctx, chatID, user.Timezone, minutes, b.now()); err != nil {
		return err
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	b.trigger()

	return b.sendMenu(ctx, chatID, b.texts.OnboardDone)
}

func (b *Bot) saveSettingsZone(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow, parts []string,
) error {
	zone, ok := zoneFromParts(parts)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	if _, ok := tz.ByZoneID(zone); !ok {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, flow.confirmState)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	if err := b.store.UpdateUserSettings(ctx, chatID, zone, user.DefaultLeadMinutes, b.now()); err != nil {
		return err
	}

	return b.finishSettings(ctx, chatID, messageID)
}

func (b *Bot) saveSettingsLead(
	ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int, flow zoneFlow, parts []string,
) error {
	minutes, ok := leadFromParts(parts)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	allowed, err := b.dialogAllowed(ctx, chatID, flow.leadState)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	if err := b.store.UpdateUserSettings(ctx, chatID, user.Timezone, minutes, b.now()); err != nil {
		return err
	}

	return b.finishSettings(ctx, chatID, messageID)
}

func (b *Bot) settingsHome(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error {
	states := []domain.DialogState{
		domain.DialogSettingsTZ,
		domain.DialogSettingsTZSearch,
		domain.DialogSettingsTZConfirm,
		domain.DialogSettingsLead,
	}

	allowed, err := b.dialogAllowed(ctx, chatID, states...)
	if err != nil {
		return err
	}

	if !allowed {
		return b.stale(ctx, q.ID)
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	text, rows, err := b.settingsView(user)
	if err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) finishSettings(ctx context.Context, chatID int64, messageID int) error {
	if err := b.applySettingsChange(ctx, chatID); err != nil {
		return err
	}

	text, rows, err := b.settingsScreen(ctx, chatID)
	if err != nil {
		return err
	}

	return b.edit(ctx, chatID, messageID, text, rows)
}

func (b *Bot) applySettingsChange(ctx context.Context, chatID int64) error {
	ids, err := b.store.ResetFutureScheduleByUser(ctx, chatID, b.now())
	if err != nil {
		return err
	}

	if err := b.redrawReminders(ctx, ids); err != nil {
		return err
	}

	b.trigger()

	return b.clearDialog(ctx, chatID)
}

func (b *Bot) settingsScreen(ctx context.Context, chatID int64) (string, [][]domain.Button, error) {
	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return "", nil, err
	}

	text, rows, err := b.settingsView(user)

	return b.savedText(text), rows, err
}

func (b *Bot) savedText(text string) string {
	return b.texts.Saved + blockSeparator + text
}

func (b *Bot) onboardZoneStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	rows, err := b.zoneRows(onboardFlow())
	if err != nil {
		return err
	}

	return b.sendInline(ctx, msg.Chat.ID, b.texts.OnboardIntro, rows)
}

func (b *Bot) onboardSearchStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	return b.searchZones(ctx, msg, onboardFlow())
}

func (b *Bot) onboardConfirmStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	return b.zonesAgain(ctx, msg, onboardFlow())
}

func (b *Bot) settingsZoneStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	rows, err := b.zoneRows(settingsFlow())
	if err != nil {
		return err
	}

	return b.sendInline(ctx, msg.Chat.ID, b.texts.ZonePrompt, rows)
}

func (b *Bot) settingsSearchStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	return b.searchZones(ctx, msg, settingsFlow())
}

func (b *Bot) settingsConfirmStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	return b.zonesAgain(ctx, msg, settingsFlow())
}

func (b *Bot) onboardLeadStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	minutes, ok, err := b.leadValue(ctx, msg)
	if err != nil || !ok {
		return err
	}

	chatID := msg.Chat.ID

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	if err := b.store.UpdateUserSettings(ctx, chatID, user.Timezone, minutes, b.now()); err != nil {
		return err
	}

	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	b.trigger()

	return b.sendMenu(ctx, chatID, b.texts.OnboardDone)
}

func (b *Bot) settingsLeadStep(ctx context.Context, msg telego.Message, _ domain.Dialog) error {
	minutes, ok, err := b.leadValue(ctx, msg)
	if err != nil || !ok {
		return err
	}

	chatID := msg.Chat.ID

	user, err := b.store.GetUser(ctx, chatID)
	if err != nil {
		return err
	}

	if err := b.store.UpdateUserSettings(ctx, chatID, user.Timezone, minutes, b.now()); err != nil {
		return err
	}

	if err := b.applySettingsChange(ctx, chatID); err != nil {
		return err
	}

	text, rows, err := b.settingsScreen(ctx, chatID)
	if err != nil {
		return err
	}

	return b.sendInline(ctx, chatID, text, rows)
}

func (b *Bot) leadValue(ctx context.Context, msg telego.Message) (int, bool, error) {
	minutes, err := domain.ParseLead(msg.Text)
	if err != nil {
		return 0, false, b.sendPlain(ctx, msg.Chat.ID, b.texts.LeadBad)
	}

	return minutes, true, nil
}

func (b *Bot) searchZones(ctx context.Context, msg telego.Message, flow zoneFlow) error {
	entries := tz.Search(msg.Text, zoneSearchLimit)
	if len(entries) == 0 {
		return b.sendPlain(ctx, msg.Chat.ID, b.texts.ZoneNoResults)
	}

	rows := make([][]domain.Button, 0, len(entries)+1)
	for _, entry := range entries {
		label, err := tz.Label(entry, b.now())
		if err != nil {
			return err
		}

		rows = append(rows, []domain.Button{{
			Text:         fmt.Sprintf(b.texts.ZonePickFmt, label),
			CallbackData: flow.pick(entry.ZoneID),
		}})
	}

	rows = append(rows, []domain.Button{{Text: b.texts.Back, CallbackData: flow.back()}})

	return b.sendInline(ctx, msg.Chat.ID, b.texts.ZonePrompt, rows)
}

func (b *Bot) zonesAgain(ctx context.Context, msg telego.Message, flow zoneFlow) error {
	if err := b.resetDialog(ctx, msg.Chat.ID, flow.start); err != nil {
		return err
	}

	rows, err := b.zoneRows(flow)
	if err != nil {
		return err
	}

	return b.sendInline(ctx, msg.Chat.ID, b.texts.ZonePrompt, rows)
}

func (b *Bot) resetDialog(ctx context.Context, chatID int64, state domain.DialogState) error {
	if err := b.clearDialog(ctx, chatID); err != nil {
		return err
	}

	return b.saveDialog(ctx, chatID, state, "")
}

func (b *Bot) zoneRows(flow zoneFlow) ([][]domain.Button, error) {
	entries := tz.Popular()
	rows := make([][]domain.Button, 0, len(entries)+1)

	for _, entry := range entries {
		label, err := tz.Label(entry, b.now())
		if err != nil {
			return nil, err
		}

		rows = append(rows, []domain.Button{{
			Text:         fmt.Sprintf(b.texts.ZonePickFmt, label),
			CallbackData: flow.pick(entry.ZoneID),
		}})
	}

	rows = append(rows, []domain.Button{{Text: b.texts.OtherCity, CallbackData: flow.search()}})

	if flow.home != nil {
		rows = append(rows, []domain.Button{{Text: b.texts.Back, CallbackData: flow.home()}})
	}

	return rows, nil
}

func (b *Bot) leadRows(flow zoneFlow) [][]domain.Button {
	choices := leadChoices()
	rows := make([][]domain.Button, 0, len(choices)/leadRowSize+1)

	for start := 0; start < len(choices); start += leadRowSize {
		end := min(start+leadRowSize, len(choices))
		row := make([]domain.Button, 0, end-start)

		for _, minutes := range choices[start:end] {
			row = append(row, domain.Button{
				Text:         fmt.Sprintf(b.texts.LeadChoiceFmt, messages.FormatLeadRU(minutes)),
				CallbackData: flow.lead(minutes),
			})
		}

		rows = append(rows, row)
	}

	if flow.home != nil {
		rows = append(rows, []domain.Button{{Text: b.texts.Back, CallbackData: flow.home()}})
	}

	return rows
}

func zoneFromParts(parts []string) (string, bool) {
	return valueFromParts(parts, zoneCallbackParts)
}

func leadFromParts(parts []string) (int, bool) {
	value, ok := valueFromParts(parts, leadCallbackParts)
	if !ok {
		return 0, false
	}

	minutes, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}

	if err := domain.ValidateLeadMinutes(minutes); err != nil {
		return 0, false
	}

	return minutes, true
}

func valueFromParts(parts []string, count int) (string, bool) {
	if len(parts) != count {
		return "", false
	}

	return parts[count-1], parts[count-1] != ""
}
