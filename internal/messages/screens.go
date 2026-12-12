package messages

import (
	"fmt"
	"strings"
)

const (
	paragraphSeparator = "\n\n"
	helpLineFmt        = "/%s — %s"

	onboardHelloText = "Привет! Я буду напоминать о приёме лекарств. Настроим всё за пару шагов."
	zonePromptText   = "Бот не знает ваше местное время. Выберите часовой пояс — по нему будут приходить напоминания. Нажмите на ближайший город:"
	leadPromptText   = "За сколько минут напоминать о приёме? Введите число минут или нажмите кнопку."
	privacyStored    = "Бот хранит ваш chat id, часовой пояс и время напоминания, лекарства, время приёма и дозы, историю приёмов и незавершённый диалог."
	privacyPurpose   = "Эти данные нужны только для того, чтобы напоминать о приёме вовремя и показывать историю."
	privacySharing   = "Бот никому не передаёт эти данные."
	privacyDeletion  = "Команда /reset полностью удаляет профиль, лекарства и историю."
)

type CoreTexts struct {
	Greeting            string
	OnboardIntro        string
	ZonePrompt          string
	ZoneSearchPrompt    string
	ZoneNoResults       string
	ZoneConfirmFmt      string
	ZonePickFmt         string
	OtherCity           string
	YesRight            string
	ChooseOther         string
	Back                string
	Cancel              string
	LeadPrompt          string
	LeadBad             string
	LeadChoiceFmt       string
	OnboardDone         string
	SettingsTitle       string
	SettingsZoneFmt     string
	SettingsNowFmt      string
	SettingsLeadFmt     string
	LeadButtonFmt       string
	SettingsZoneButton  string
	SettingsResetButton string
	Saved               string
	HistoryTitle        string
	HistoryEmpty        string
	HistoryTakenFmt     string
	HistoryLateFmt      string
	HistorySkippedFmt   string
	HistoryMissedFmt    string
	AdherenceTitle      string
	AdherenceFmt        string
	Help                string
	Privacy             string
	ResetPrompt         string
	ResetYes            string
	ResetDone           string
	CancelDone          string
	CancelNothing       string
	StaleButton         string
	UnknownCommand      string
	UnknownText         string
	GenericError        string
}

func CoreRU() CoreTexts {
	return CoreTexts{
		Greeting:            "Привет! Я напоминаю о приёме лекарств.",
		OnboardIntro:        onboardHelloText + paragraphSeparator + zonePromptText,
		ZonePrompt:          zonePromptText,
		ZoneSearchPrompt:    "Введите ближайший город, например «Екатеринбург» или «Berlin»:",
		ZoneNoResults:       "Ничего не найдено. Попробуйте другое написание.",
		ZoneConfirmFmt:      "%s — сейчас %s. Верно?",
		ZonePickFmt:         "📍 %s",
		OtherCity:           "🔍 Другой город",
		YesRight:            "✅ Да, верно",
		ChooseOther:         "🔄 Выбрать другой",
		Back:                backLabel,
		Cancel:              cancelLabel,
		LeadPrompt:          leadPromptText,
		LeadBad:             "Не понял. Укажите время в минутах: 15, 30 или 1ч.",
		LeadChoiceFmt:       "⏰ %s",
		OnboardDone:         "Готово! Можно добавить первое лекарство.",
		SettingsTitle:       "Настройки",
		SettingsZoneFmt:     "Часовой пояс: %s",
		SettingsNowFmt:      "Сейчас у вас %s",
		SettingsLeadFmt:     "Напоминать заранее: %s",
		LeadButtonFmt:       "⏰ Напоминать заранее: %s",
		SettingsZoneButton:  "🌐 Часовой пояс",
		SettingsResetButton: emojiDelete + " Удалить все данные",
		Saved:               "Настройки сохранены.",
		HistoryTitle:        "Приёмы за последние 7 дней",
		HistoryEmpty:        "За последние 7 дней приёмов не было.",
		HistoryTakenFmt:     "✅ %s — %s",
		HistoryLateFmt:      "✅ %s — %s (с опозданием)",
		HistorySkippedFmt:   emojiSkipped + " %s — %s",
		HistoryMissedFmt:    "❌ %s — %s",
		AdherenceTitle:      "Выполнение за 7 дней",
		AdherenceFmt:        "%s: %d%% (%d из %d)",
		Help:                helpText(),
		Privacy:             privacyText(),
		ResetPrompt:         "Удалить все данные? Профиль, лекарства и история исчезнут безвозвратно.",
		ResetYes:            emojiDelete + " Да, удалить всё",
		ResetDone:           "Все данные удалены. Нажмите /start, чтобы начать заново.",
		CancelDone:          "Действие отменено.",
		CancelNothing:       "Нечего отменять.",
		StaleButton:         "Эта кнопка больше не действует.",
		UnknownCommand:      "Не знаю такую команду. Список команд: /help.",
		UnknownText:         "Не понимаю. Воспользуйтесь меню или командой /help.",
		GenericError:        "Что-то пошло не так. Попробуйте ещё раз.",
	}
}

func helpText() string {
	cmds := Commands()

	lines := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		lines = append(lines, fmt.Sprintf(helpLineFmt, cmd.Name, cmd.Description))
	}

	return strings.Join(lines, lineSeparator)
}

func privacyText() string {
	return strings.Join([]string{privacyStored, privacyPurpose, privacySharing, privacyDeletion}, paragraphSeparator)
}
