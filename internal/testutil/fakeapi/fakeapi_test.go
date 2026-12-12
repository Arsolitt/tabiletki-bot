package fakeapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego"
)

const (
	testChatID            = 4242
	testMessageID         = 900
	testUpdateID          = 11
	testRetryAfter        = 7
	concurrentWorkers     = 8
	messagesPerWorker     = 5
	longPollTimeout       = 1
	updateDeliveryTimeout = 3 * time.Second
)

func TestRejectsRequestsOutsideTheRoute(t *testing.T) {
	server := New(t)

	status, body := send(t, server, http.MethodPost, "/bot"+strings.Repeat("9", 46)+"/getMe", "{}")
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want %d", status, http.StatusUnauthorized)
	}
	if body["description"] != unauthorized {
		t.Fatalf("wrong token description = %v, want %q", body["description"], unauthorized)
	}

	status, _ = send(t, server, http.MethodGet, "/bot"+Token+"/getMe", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong http method status = %d, want %d", status, http.StatusUnauthorized)
	}

	status, body = postJSON(t, server, "deleteWebhook", map[string]any{})
	if status != http.StatusBadRequest {
		t.Fatalf("unsupported method status = %d, want %d", status, http.StatusBadRequest)
	}
	description, _ := body["description"].(string)
	if !strings.Contains(description, "unsupported method deleteWebhook") {
		t.Fatalf("unsupported method description = %q", description)
	}
	if calls := server.CallsTo("deleteWebhook"); len(calls) != 1 {
		t.Fatalf("unsupported method calls = %d, want 1", len(calls))
	}
}

func TestAnswersIdentityAndCommands(t *testing.T) {
	server := New(t)

	status, body := postJSON(t, server, methodGetMe, map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("getMe status = %d, want %d", status, http.StatusOK)
	}
	identity, ok := body["result"].(map[string]any)
	if !ok {
		t.Fatalf("getMe result = %v, want an object", body["result"])
	}
	if identity["id"] != float64(botID) || identity["username"] != "tabiletki_test_bot" {
		t.Fatalf("getMe identity = %v", identity)
	}

	bot := server.Bot(t)
	me, err := bot.GetMe(t.Context())
	if err != nil {
		t.Fatalf("get me: %v", err)
	}
	if me.ID != botID || me.Username != "tabiletki_test_bot" || !me.IsBot {
		t.Fatalf("decoded identity = %+v", me)
	}

	if err := bot.SetMyCommands(t.Context(), &telego.SetMyCommandsParams{
		Commands: []telego.BotCommand{{Command: "start", Description: "Старт"}},
	}); err != nil {
		t.Fatalf("set my commands: %v", err)
	}

	status, body = postJSON(t, server, methodSetMyCommands, map[string]any{})
	if status != http.StatusOK || body["result"] != true {
		t.Fatalf("setMyCommands answer = %d %v, want 200 true", status, body["result"])
	}
}

func TestSendMessageNumbersMessagesAndRecordsBodies(t *testing.T) {
	server := New(t)
	bot := server.Bot(t)

	first, err := bot.SendMessage(t.Context(), &telego.SendMessageParams{
		ChatID: telego.ChatID{ID: testChatID},
		Text:   "выпить таблетку",
	})
	if err != nil {
		t.Fatalf("send first message: %v", err)
	}
	second, err := bot.SendMessage(t.Context(), &telego.SendMessageParams{
		ChatID: telego.ChatID{ID: testChatID},
		Text:   "выпить вторую таблетку",
	})
	if err != nil {
		t.Fatalf("send second message: %v", err)
	}

	if first.MessageID != firstMessageID || second.MessageID != firstMessageID+1 {
		t.Fatalf("message ids = %d, %d, want %d, %d",
			first.MessageID, second.MessageID, firstMessageID, firstMessageID+1)
	}
	if first.Text != "выпить таблетку" || first.Chat.ID != testChatID || first.Chat.Type != chatPrivate {
		t.Fatalf("first message = %+v", first)
	}
	if first.Date == 0 {
		t.Fatal("first message has no date")
	}

	calls := server.CallsTo(methodSendMessage)
	if len(calls) != 2 {
		t.Fatalf("recorded sendMessage calls = %d, want 2", len(calls))
	}
	if got := calls[0].Body[keyChatID]; got != float64(testChatID) {
		t.Fatalf("recorded chat_id = %v, want %d", got, testChatID)
	}
	if got := calls[0].Body[keyText]; got != "выпить таблетку" {
		t.Fatalf("recorded text = %v", got)
	}
	if got := calls[1].Body[keyText]; got != "выпить вторую таблетку" {
		t.Fatalf("recorded second text = %v", got)
	}
}

func TestAnswersEditsAndCallbackQueries(t *testing.T) {
	server := New(t)
	bot := server.Bot(t)

	edited, err := bot.EditMessageText(t.Context(), &telego.EditMessageTextParams{
		ChatID:    telego.ChatID{ID: testChatID},
		MessageID: testMessageID,
		Text:      "таблетка принята",
	})
	if err != nil {
		t.Fatalf("edit message text: %v", err)
	}
	if edited.MessageID != testMessageID || edited.Text != "таблетка принята" {
		t.Fatalf("edited message = %+v", edited)
	}

	replied, err := bot.EditMessageReplyMarkup(t.Context(), &telego.EditMessageReplyMarkupParams{
		ChatID:    telego.ChatID{ID: testChatID},
		MessageID: testMessageID,
		ReplyMarkup: &telego.InlineKeyboardMarkup{
			InlineKeyboard: [][]telego.InlineKeyboardButton{{{Text: "Принял", CallbackData: "taken"}}},
		},
	})
	if err != nil {
		t.Fatalf("edit message reply markup: %v", err)
	}
	if replied.MessageID != testMessageID {
		t.Fatalf("replied message id = %d, want %d", replied.MessageID, testMessageID)
	}

	if err := bot.AnswerCallbackQuery(t.Context(), &telego.AnswerCallbackQueryParams{
		CallbackQueryID: "callback-1",
		Text:            "ок",
	}); err != nil {
		t.Fatalf("answer callback query: %v", err)
	}

	status, answer := postJSON(t, server, methodAnswerCallbackQuery, map[string]any{
		"callback_query_id": "callback-2",
	})
	if status != http.StatusOK || answer["result"] != true {
		t.Fatalf("answerCallbackQuery answer = %d %v, want 200 true", status, answer["result"])
	}

	if calls := server.CallsTo(methodEditMessageText); len(calls) != 1 ||
		calls[0].Body[keyMessageID] != float64(testMessageID) {
		t.Fatalf("recorded editMessageText calls = %v", calls)
	}
	if calls := server.CallsTo(methodEditMessageReplyMarkup); len(calls) != 1 ||
		calls[0].Body[keyMessageID] != float64(testMessageID) {
		t.Fatalf("recorded editMessageReplyMarkup calls = %v", calls)
	}
	calls := server.CallsTo(methodAnswerCallbackQuery)
	if len(calls) != 2 ||
		calls[0].Body["callback_query_id"] != "callback-1" ||
		calls[1].Body["callback_query_id"] != "callback-2" {
		t.Fatalf("recorded answerCallbackQuery calls = %v", calls)
	}
}

func TestScriptedErrorIsConsumedOnce(t *testing.T) {
	server := New(t)

	server.FailNext(ScriptedError{
		Method:      methodSendMessage,
		Code:        http.StatusTooManyRequests,
		Description: "Too Many Requests: retry after 7",
		RetryAfter:  testRetryAfter,
	})

	status, body := postJSON(t, server, methodSendMessage, map[string]any{
		keyChatID: testChatID,
		keyText:   "первое",
	})
	if status != http.StatusTooManyRequests {
		t.Fatalf("scripted status = %d, want %d", status, http.StatusTooManyRequests)
	}
	if body["error_code"] != float64(http.StatusTooManyRequests) {
		t.Fatalf("scripted error_code = %v", body["error_code"])
	}
	parameters, ok := body["parameters"].(map[string]any)
	if !ok || parameters["retry_after"] != float64(testRetryAfter) {
		t.Fatalf("scripted parameters = %v, want retry_after %d", body["parameters"], testRetryAfter)
	}

	status, body = postJSON(t, server, methodSendMessage, map[string]any{
		keyChatID: testChatID,
		keyText:   "второе",
	})
	if status != http.StatusOK {
		t.Fatalf("next status = %d, want %d", status, http.StatusOK)
	}
	result, ok := body["result"].(map[string]any)
	if !ok || result[keyMessageID] != float64(firstMessageID) {
		t.Fatalf("next result = %v, want message %d", body["result"], firstMessageID)
	}

	if calls := server.CallsTo(methodSendMessage); len(calls) != 2 {
		t.Fatalf("recorded sendMessage calls = %d, want 2", len(calls))
	}
}

func TestUpdatesArePoppedAboveOffset(t *testing.T) {
	server := New(t)
	bot := server.Bot(t)

	server.PushUpdate(telego.Update{
		UpdateID: testUpdateID,
		Message: &telego.Message{
			MessageID: testMessageID,
			Chat:      telego.Chat{ID: testChatID, Type: chatPrivate},
			Text:      "пора принять таблетку",
		},
	})

	blocked, err := bot.GetUpdates(t.Context(), &telego.GetUpdatesParams{Offset: testUpdateID + 1})
	if err != nil {
		t.Fatalf("get updates above offset: %v", err)
	}
	if len(blocked) != 0 {
		t.Fatalf("updates above offset = %+v, want none", blocked)
	}

	updates, err := bot.GetUpdates(t.Context(), &telego.GetUpdatesParams{Offset: 0})
	if err != nil {
		t.Fatalf("get updates at offset zero: %v", err)
	}
	if len(updates) != 1 || updates[0].UpdateID != testUpdateID {
		t.Fatalf("updates at offset zero = %+v", updates)
	}
	if updates[0].Message == nil || updates[0].Message.Text != "пора принять таблетку" {
		t.Fatalf("decoded update message = %+v", updates[0].Message)
	}

	again, err := bot.GetUpdates(t.Context(), &telego.GetUpdatesParams{Offset: 0})
	if err != nil {
		t.Fatalf("second get updates: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("updates after pop = %+v, want none", again)
	}
}

func TestLongPollingReceivesPushedUpdate(t *testing.T) {
	server := New(t)
	bot := server.Bot(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	updates, err := bot.UpdatesViaLongPolling(ctx, &telego.GetUpdatesParams{Timeout: longPollTimeout})
	if err != nil {
		t.Fatalf("start long polling: %v", err)
	}

	server.PushUpdate(telego.Update{UpdateID: testUpdateID})

	select {
	case update, open := <-updates:
		if !open {
			t.Fatal("update channel closed before delivery")
		}
		if update.UpdateID != testUpdateID {
			t.Fatalf("delivered update id = %d, want %d", update.UpdateID, testUpdateID)
		}
	case <-time.After(updateDeliveryTimeout):
		t.Fatal("pushed update was not delivered")
	}
}

func TestConcurrentSendsRecordEveryCall(t *testing.T) {
	server := New(t)
	bot := server.Bot(t)

	sent := make([][]int, concurrentWorkers)
	var wg sync.WaitGroup

	for worker := range concurrentWorkers {
		wg.Go(func() {
			for message := range messagesPerWorker {
				answer, err := bot.SendMessage(t.Context(), &telego.SendMessageParams{
					ChatID: telego.ChatID{ID: testChatID},
					Text:   strconv.Itoa(worker) + ":" + strconv.Itoa(message),
				})
				if err != nil {
					t.Errorf("send message: %v", err)
					return
				}
				sent[worker] = append(sent[worker], answer.MessageID)
			}
		})
	}

	wg.Wait()

	calls := server.CallsTo(methodSendMessage)
	if len(calls) != concurrentWorkers*messagesPerWorker {
		t.Fatalf("recorded sendMessage calls = %d, want %d", len(calls), concurrentWorkers*messagesPerWorker)
	}

	ids := make(map[int]struct{}, len(calls))
	for _, workerIDs := range sent {
		for _, id := range workerIDs {
			ids[id] = struct{}{}
		}
	}
	if len(ids) != len(calls) {
		t.Fatalf("unique message ids = %d, want %d", len(ids), len(calls))
	}
	for id := range ids {
		if id < firstMessageID || id >= firstMessageID+len(calls) {
			t.Fatalf("message id %d outside the expected range", id)
		}
	}
}

func TestResetClearsRecordedState(t *testing.T) {
	server := New(t)
	bot := server.Bot(t)

	server.FailNext(ScriptedError{Method: methodSendMessage, Code: http.StatusBadRequest, Description: "broken"})
	server.PushUpdate(telego.Update{UpdateID: testUpdateID})

	if _, err := bot.SendMessage(t.Context(), &telego.SendMessageParams{
		ChatID: telego.ChatID{ID: testChatID},
		Text:   "до сброса",
	}); err == nil {
		t.Fatal("scripted error was not returned")
	}

	server.Reset()

	if calls := server.Calls(); len(calls) != 0 {
		t.Fatalf("calls after reset = %d, want 0", len(calls))
	}
	updates, err := bot.GetUpdates(t.Context(), &telego.GetUpdatesParams{Offset: 0})
	if err != nil || len(updates) != 0 {
		t.Fatalf("updates after reset = %+v, %v", updates, err)
	}

	message, err := bot.SendMessage(t.Context(), &telego.SendMessageParams{
		ChatID: telego.ChatID{ID: testChatID},
		Text:   "после сброса",
	})
	if err != nil {
		t.Fatalf("send after reset: %v", err)
	}
	if message.MessageID != firstMessageID {
		t.Fatalf("message id after reset = %d, want %d", message.MessageID, firstMessageID)
	}
}

func send(t *testing.T, server *Server, httpMethod, path, payload string) (int, map[string]any) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), httpMethod, server.URL()+path, strings.NewReader(payload))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()

	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	return response.StatusCode, body
}

func postJSON(t *testing.T, server *Server, method string, payload any) (int, map[string]any) {
	t.Helper()

	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}

	return send(t, server, http.MethodPost, "/bot"+Token+"/"+method, string(data))
}
