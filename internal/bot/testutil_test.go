package bot

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
	"github.com/Arsolitt/tabiletki_bot/internal/testutil/fakeapi"
)

const (
	fixtureChatID        int64 = 1001
	fixtureZone                = "Europe/Moscow"
	fixtureLead                = 15
	incomingUpdateID           = 1
	incomingMessageID          = 1
	callbackQueryID            = "callback"
	methodSendMessage          = "sendMessage"
	methodEditMessage          = "editMessageText"
	methodAnswerCallback       = "answerCallbackQuery"
	fieldText                  = "text"
	fieldReplyMarkup           = "reply_markup"
	fieldMessageID             = "message_id"
	fieldCallbackData          = "callback_data"
	fieldInlineKeyboard        = "inline_keyboard"
	fieldKeyboard              = "keyboard"

	pollInterval   = 5 * time.Millisecond
	waitTimeout    = 5 * time.Second
	shortPause     = 20 * time.Millisecond
	barrierTimeout = 2 * time.Second
)

type testBot struct {
	*Bot

	t        *testing.T
	Fake     *fakeapi.Server
	Store    *storage.Store
	triggers *atomic.Int64
	ChatID   int64
}

type SentMessage struct {
	Text   string
	Inline [][]domain.Button
	Reply  [][]string
}

type Edit struct {
	Text      string
	Inline    [][]domain.Button
	MessageID int
}

func newTestBot(t *testing.T, extra ...Routes) *testBot {
	t.Helper()

	ctx := context.Background()

	store, err := storage.Open(ctx, filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	fake := fakeapi.New(t)
	telegram := fake.Bot(t)
	logger := slog.New(slog.DiscardHandler)
	triggers := &atomic.Int64{}

	tb := &testBot{
		Fake:     fake,
		Store:    store,
		ChatID:   fixtureChatID,
		t:        t,
		triggers: triggers,
	}
	tb.Bot = New(Deps{
		Bot:   telegram,
		Store: store,
		Sender: sender.New(telegram, sender.Options{
			PerChatInterval: time.Nanosecond,
			GlobalInterval:  time.Nanosecond,
		}, logger),
		Logger:  logger,
		Trigger: func() { triggers.Add(1) },
	})

	for _, routes := range extra {
		tb.Mount(routes)
	}

	tb.seedUser(tb.ChatID)

	return tb
}

func (tb *testBot) NewUser(chatID int64) {
	tb.t.Helper()

	if _, err := tb.Store.TouchUser(context.Background(), chatID, time.Now()); err != nil {
		tb.t.Fatalf("touch user %d: %v", chatID, err)
	}
}

func (tb *testBot) Say(chatID int64, text string) telego.Update {
	return messageUpdate(chatID, text, nil)
}

func (tb *testBot) Cmd(chatID int64, text string) telego.Update {
	length := strings.IndexFunc(text, unicode.IsSpace)
	if length < 0 {
		length = len(text)
	}

	entities := []telego.MessageEntity{{
		Type:   telego.EntityTypeBotCommand,
		Offset: 0,
		Length: length,
	}}

	return messageUpdate(chatID, text, entities)
}

func (tb *testBot) Press(chatID int64, messageID int, data string) telego.Update {
	return telego.Update{
		UpdateID: incomingUpdateID,
		CallbackQuery: &telego.CallbackQuery{
			ID:   callbackQueryID,
			From: telego.User{ID: chatID, FirstName: "Tester"},
			Message: &telego.Message{
				MessageID: messageID,
				Chat:      telego.Chat{ID: chatID, Type: telego.ChatTypePrivate},
			},
			Data: data,
		},
	}
}

func (tb *testBot) Do(u telego.Update) {
	tb.t.Helper()

	if err := tb.Dispatch(context.Background(), u); err != nil {
		tb.t.Fatalf("dispatch update %d: %v", u.UpdateID, err)
	}
}

func (tb *testBot) Sent() []SentMessage {
	calls := tb.Fake.CallsTo(methodSendMessage)
	sent := make([]SentMessage, 0, len(calls))

	for _, call := range calls {
		inline, reply := parseMarkup(call.Body[fieldReplyMarkup])
		sent = append(sent, SentMessage{Text: stringValue(call.Body[fieldText]), Inline: inline, Reply: reply})
	}

	return sent
}

func (tb *testBot) Edits() []Edit {
	calls := tb.Fake.CallsTo(methodEditMessage)
	edits := make([]Edit, 0, len(calls))

	for _, call := range calls {
		inline, _ := parseMarkup(call.Body[fieldReplyMarkup])
		edits = append(edits, Edit{
			MessageID: int(numberValue(call.Body[fieldMessageID])),
			Text:      stringValue(call.Body[fieldText]),
			Inline:    inline,
		})
	}

	return edits
}

func (tb *testBot) Toasts() []string {
	calls := tb.Fake.CallsTo(methodAnswerCallback)
	toasts := make([]string, 0, len(calls))

	for _, call := range calls {
		toasts = append(toasts, stringValue(call.Body[fieldText]))
	}

	return toasts
}

func (tb *testBot) Triggers() int {
	return int(tb.triggers.Load())
}

func (tb *testBot) SeedMed(med domain.Medication) domain.Medication {
	tb.t.Helper()

	if med.ChatID == 0 {
		med.ChatID = tb.ChatID
	}

	created, err := tb.Store.CreateMedication(context.Background(), med, time.Now())
	if err != nil {
		tb.t.Fatalf("seed medication: %v", err)
	}

	return created
}

func (tb *testBot) Med(id int64) domain.Medication {
	tb.t.Helper()

	med, err := tb.Store.GetMedication(context.Background(), tb.ChatID, id)
	if err != nil {
		tb.t.Fatalf("load medication %d: %v", id, err)
	}

	return med
}

func (tb *testBot) seedUser(chatID int64) {
	tb.t.Helper()

	tb.NewUser(chatID)

	ctx := context.Background()
	if err := tb.Store.UpdateUserSettings(ctx, chatID, fixtureZone, fixtureLead, time.Now()); err != nil {
		tb.t.Fatalf("set settings of %d: %v", chatID, err)
	}

	if err := tb.Store.DeleteDialog(ctx, chatID); err != nil {
		tb.t.Fatalf("make dialog of %d idle: %v", chatID, err)
	}
}

func messageUpdate(chatID int64, text string, entities []telego.MessageEntity) telego.Update {
	return telego.Update{
		UpdateID: incomingUpdateID,
		Message: &telego.Message{
			MessageID: incomingMessageID,
			From:      &telego.User{ID: chatID, FirstName: "Tester"},
			Chat:      telego.Chat{ID: chatID, Type: telego.ChatTypePrivate},
			Text:      text,
			Entities:  entities,
		},
	}
}

func parseMarkup(value any) ([][]domain.Button, [][]string) {
	markup, ok := value.(map[string]any)
	if !ok {
		return nil, nil
	}

	return parseInline(markup[fieldInlineKeyboard]), parseReply(markup[fieldKeyboard])
}

func parseInline(value any) [][]domain.Button {
	rows, ok := value.([]any)
	if !ok {
		return nil
	}

	inline := make([][]domain.Button, 0, len(rows))

	for _, rawRow := range rows {
		row, ok := rawRow.([]any)
		if !ok {
			continue
		}

		buttons := make([]domain.Button, 0, len(row))
		for _, rawButton := range row {
			button, ok := rawButton.(map[string]any)
			if !ok {
				continue
			}

			buttons = append(buttons, domain.Button{
				Text:         stringValue(button[fieldText]),
				CallbackData: stringValue(button[fieldCallbackData]),
			})
		}

		inline = append(inline, buttons)
	}

	if len(inline) == 0 {
		return nil
	}

	return inline
}

func parseReply(value any) [][]string {
	rows, ok := value.([]any)
	if !ok {
		return nil
	}

	reply := make([][]string, 0, len(rows))

	for _, rawRow := range rows {
		row, ok := rawRow.([]any)
		if !ok {
			continue
		}

		labels := make([]string, 0, len(row))
		for _, rawLabel := range row {
			label, ok := rawLabel.(map[string]any)
			if !ok {
				continue
			}

			labels = append(labels, stringValue(label[fieldText]))
		}

		reply = append(reply, labels)
	}

	if len(reply) == 0 {
		return nil
	}

	return reply
}

func stringValue(value any) string {
	text, _ := value.(string)

	return text
}

func numberValue(value any) float64 {
	number, _ := value.(float64)

	return number
}
