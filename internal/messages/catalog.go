package messages

import "github.com/Arsolitt/tabiletki_bot/internal/domain"

const (
	MenuAddMed   = "➕ Добавить лекарство"
	MenuMyMeds   = "💊 Мои лекарства"
	MenuHistory  = "🕘 История"
	MenuSettings = emojiSettings + " Настройки"
)

func Commands() []domain.Command {
	return []domain.Command{
		{Name: "start", Description: "Начать или открыть меню"},
		{Name: "help", Description: "Как пользоваться ботом"},
		{Name: "new", Description: "Добавить лекарство"},
		{Name: "list", Description: "Мои лекарства"},
		{Name: "settings", Description: "Часовой пояс и время напоминания"},
		{Name: "history", Description: "Приёмы за последние 7 дней"},
		{Name: "cancel", Description: "Отменить текущее действие"},
		{Name: "reset", Description: "Удалить все данные"},
		{Name: "privacy", Description: "Какие данные хранит бот"},
	}
}

func MenuKeyboard() [][]string {
	return [][]string{
		{MenuAddMed, MenuMyMeds},
		{MenuHistory, MenuSettings},
	}
}

func MenuCommand(label string) (string, bool) {
	switch label {
	case MenuAddMed:
		return "new", true
	case MenuMyMeds:
		return "list", true
	case MenuHistory:
		return "history", true
	case MenuSettings:
		return "settings", true
	default:
		return "", false
	}
}
