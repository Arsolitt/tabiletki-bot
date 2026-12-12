package messages

// These code points default to text presentation, so the variation selector keeps them emoji.
const (
	emojiSkipped  = "⏭\uFE0F"
	emojiSettings = "⚙\uFE0F"
	emojiBack     = "⬅\uFE0F"
	emojiNext     = "➡\uFE0F"
	emojiPause    = "⏸\uFE0F"
	emojiResume   = "▶\uFE0F"
	emojiEdit     = "✏\uFE0F"
	emojiNoDate   = "♾\uFE0F"
	emojiDelete   = "🗑\uFE0F"
	emojiArchive  = "🗂\uFE0F"
)

const (
	backLabel   = emojiBack + " Назад"
	cancelLabel = "❌ Отмена"
	skipLabel   = emojiSkipped + " Пропустить"
	nextLabel   = emojiNext + " Далее"
)
