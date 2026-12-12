package sender_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego/telegoapi"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/testutil/fakeapi"
)

const (
	testChatID    = 4242
	otherChatID   = 9001
	thirdChatID   = 5150
	testMessageID = 77

	testPerChat          = time.Second
	scriptedRetryAfter   = 7
	testMaxRetries       = 2
	globalTestInterval   = 10 * time.Millisecond
	globalSpacing        = time.Second
	rateLimitDescription = "Too Many Requests: retry after 7"
)

type testClock struct {
	now    time.Time
	delays []time.Duration
	mu     sync.Mutex
	frozen bool
}

func newTestClock() *testClock {
	return &testClock{now: time.Date(2026, time.December, 12, 9, 0, 0, 0, time.UTC)}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *testClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.delays = append(c.delays, d)
	if !c.frozen {
		c.now = c.now.Add(d)
	}

	return nil
}

func (c *testClock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]time.Duration(nil), c.delays...)
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

func newSender(t *testing.T, server *fakeapi.Server, opts sender.Options) *sender.Sender {
	t.Helper()

	return sender.New(server.Bot(t), opts, slog.New(slog.DiscardHandler))
}

func oneBody(t *testing.T, server *fakeapi.Server, method string) map[string]any {
	t.Helper()

	calls := server.CallsTo(method)
	if len(calls) != 1 {
		t.Fatalf("%s calls = %d, want 1", method, len(calls))
	}

	return calls[0].Body
}

func object(t *testing.T, value any) map[string]any {
	t.Helper()

	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%v is not an object", value)
	}

	return object
}

func list(t *testing.T, value any) []any {
	t.Helper()

	list, ok := value.([]any)
	if !ok {
		t.Fatalf("%v is not a list", value)
	}

	return list
}

func inlineButton(t *testing.T, body map[string]any, row, column int) map[string]any {
	t.Helper()

	markup := object(t, body["reply_markup"])
	rows := list(t, markup["inline_keyboard"])
	if len(rows) <= row {
		t.Fatalf("inline keyboard rows = %d, want more than %d", len(rows), row)
	}

	buttons := list(t, rows[row])
	if len(buttons) <= column {
		t.Fatalf("buttons in row %d = %d, want more than %d", row, len(buttons), column)
	}

	return object(t, buttons[column])
}

func assertSilentFields(t *testing.T, body map[string]any) {
	t.Helper()

	if value, found := body["parse_mode"]; found {
		t.Fatalf("request sets parse_mode = %v", value)
	}
	if value, found := body["disable_notification"]; found {
		t.Fatalf("request sets disable_notification = %v", value)
	}
}

func TestSendPostsPlainTextWithInlineKeyboard(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	s := newSender(t, server, sender.Options{Now: clock.Now, Sleep: clock.Sleep})

	if _, err := s.Send(t.Context(), testChatID, "Пора принять таблетку", [][]domain.Button{
		{{Text: "Выпил", CallbackData: "intake:42"}},
	}); err != nil {
		t.Fatalf("send: %v", err)
	}

	body := oneBody(t, server, "sendMessage")
	if body["chat_id"] != float64(testChatID) {
		t.Fatalf("chat_id = %v, want %d", body["chat_id"], testChatID)
	}
	if body["text"] != "Пора принять таблетку" {
		t.Fatalf("text = %v", body["text"])
	}
	assertSilentFields(t, body)

	button := inlineButton(t, body, 0, 0)
	if button["text"] != "Выпил" || button["callback_data"] != "intake:42" {
		t.Fatalf("button = %v", button)
	}
}

func TestSendWithoutKeyboardPostsNoReplyMarkup(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	if _, err := s.Send(t.Context(), testChatID, "Напоминание без кнопок", nil); err != nil {
		t.Fatalf("send: %v", err)
	}

	if value, found := oneBody(t, server, "sendMessage")["reply_markup"]; found {
		t.Fatalf("reply_markup = %v, want none", value)
	}
}

func TestSendReturnsServerMessageID(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	s := newSender(t, server, sender.Options{Now: clock.Now, Sleep: clock.Sleep})

	first, err := s.Send(t.Context(), testChatID, "первое", nil)
	if err != nil {
		t.Fatalf("first send: %v", err)
	}

	second, err := s.SendWithMenu(t.Context(), otherChatID, "второе", [][]string{{"Хорошо"}})
	if err != nil {
		t.Fatalf("second send: %v", err)
	}

	if first <= 0 || second != first+1 {
		t.Fatalf("message ids = %d, %d, want consecutive ids from the server", first, second)
	}
}

func TestSendWithMenuPostsPersistentReplyKeyboard(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	if _, err := s.SendWithMenu(t.Context(), testChatID, "Выберите действие", [][]string{
		{"Выпил"},
		{"Отложил", "Пропустил"},
	}); err != nil {
		t.Fatalf("send with menu: %v", err)
	}

	body := oneBody(t, server, "sendMessage")
	assertSilentFields(t, body)

	markup := object(t, body["reply_markup"])
	if markup["resize_keyboard"] != true || markup["is_persistent"] != true {
		t.Fatalf("reply keyboard flags = %v", markup)
	}

	rows := list(t, markup["keyboard"])
	if len(rows) != 2 {
		t.Fatalf("keyboard rows = %d, want 2", len(rows))
	}

	firstRow := list(t, rows[0])
	if button := object(t, firstRow[0]); button["text"] != "Выпил" {
		t.Fatalf("first button = %v", button)
	}
}

func TestEditPostsTextAndKeyboard(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	err := s.Edit(t.Context(), testChatID, testMessageID, "Новый текст", [][]domain.Button{
		{{Text: "Готово", CallbackData: "done"}},
	})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}

	body := oneBody(t, server, "editMessageText")
	if body["chat_id"] != float64(testChatID) || body["message_id"] != float64(testMessageID) {
		t.Fatalf("edit target = %v, want chat %d message %d", body, testChatID, testMessageID)
	}
	if body["text"] != "Новый текст" {
		t.Fatalf("text = %v", body["text"])
	}
	assertSilentFields(t, body)

	button := inlineButton(t, body, 0, 0)
	if button["text"] != "Готово" || button["callback_data"] != "done" {
		t.Fatalf("button = %v", button)
	}
}

func TestEditWithNilKeyboardClearsMarkup(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	if err := s.Edit(t.Context(), testChatID, testMessageID, "Без кнопок", nil); err != nil {
		t.Fatalf("edit: %v", err)
	}

	markup := object(t, oneBody(t, server, "editMessageText")["reply_markup"])
	if keyboard := list(t, markup["inline_keyboard"]); len(keyboard) != 0 {
		t.Fatalf("inline keyboard = %v, want empty", keyboard)
	}
}

func TestAnswerCallbackPostsIDAndText(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	if err := s.AnswerCallback(t.Context(), "callback-1", "Записано"); err != nil {
		t.Fatalf("answer callback: %v", err)
	}

	body := oneBody(t, server, "answerCallbackQuery")
	if body["callback_query_id"] != "callback-1" || body["text"] != "Записано" {
		t.Fatalf("answer body = %v", body)
	}
	assertSilentFields(t, body)
}

func TestSetCommandsPostsBotCommands(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	if err := s.SetCommands(t.Context(), []domain.Command{
		{Name: "start", Description: "Начать"},
		{Name: "help", Description: "Помощь"},
	}); err != nil {
		t.Fatalf("set commands: %v", err)
	}

	commands := list(t, oneBody(t, server, "setMyCommands")["commands"])
	if len(commands) != 2 {
		t.Fatalf("commands = %d, want 2", len(commands))
	}

	command := object(t, commands[0])
	if command["command"] != "start" || command["description"] != "Начать" {
		t.Fatalf("first command = %v", command)
	}
}

func TestSendWaitsAndRetriesAfterRateLimit(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	clock.frozen = true
	s := newSender(t, server, sender.Options{Now: clock.Now, Sleep: clock.Sleep})

	server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: rateLimitDescription,
		Code:        http.StatusTooManyRequests,
		RetryAfter:  scriptedRetryAfter,
	})

	if _, err := s.Send(t.Context(), testChatID, "текст", nil); err != nil {
		t.Fatalf("send after rate limit: %v", err)
	}

	if sleeps := clock.Sleeps(); len(sleeps) != 1 || sleeps[0] != scriptedRetryAfter*time.Second {
		t.Fatalf("sleeps = %v, want one wait of the retry delay", sleeps)
	}
	if calls := server.CallsTo("sendMessage"); len(calls) != 2 {
		t.Fatalf("sendMessage calls = %d, want 2", len(calls))
	}
}

func TestSendWaitsOneSecondWithoutRetryParameters(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	clock.frozen = true
	s := newSender(t, server, sender.Options{Now: clock.Now, Sleep: clock.Sleep})

	server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Too Many Requests: retry later",
		Code:        http.StatusTooManyRequests,
	})

	if _, err := s.Send(t.Context(), testChatID, "текст", nil); err != nil {
		t.Fatalf("send after rate limit: %v", err)
	}

	if sleeps := clock.Sleeps(); len(sleeps) != 1 || sleeps[0] != time.Second {
		t.Fatalf("sleeps = %v, want one second", sleeps)
	}
}

func TestSendGivesUpAfterMaxRetries(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	s := newSender(t, server, sender.Options{Now: clock.Now, Sleep: clock.Sleep, MaxRetries: testMaxRetries})

	for range testMaxRetries + 1 {
		server.FailNext(fakeapi.ScriptedError{
			Method:      "sendMessage",
			Description: "Too Many Requests: retry later",
			Code:        http.StatusTooManyRequests,
		})
	}

	_, err := s.Send(t.Context(), testChatID, "текст", nil)
	if err == nil {
		t.Fatal("send succeeded after exhausting the retries")
	}

	var apiErr *telegoapi.Error
	if !errors.As(err, &apiErr) || apiErr.ErrorCode != http.StatusTooManyRequests {
		t.Fatalf("error = %v, want the rate limit error", err)
	}
	if !strings.Contains(err.Error(), "sendMessage") {
		t.Fatalf("error = %v, want the method name", err)
	}
	if calls := server.CallsTo("sendMessage"); len(calls) != testMaxRetries+1 {
		t.Fatalf("sendMessage calls = %d, want %d", len(calls), testMaxRetries+1)
	}
	if sleeps := clock.Sleeps(); len(sleeps) != testMaxRetries {
		t.Fatalf("sleeps = %d, want %d", len(sleeps), testMaxRetries)
	}
}

func TestSendReportsBlockedChat(t *testing.T) {
	server := fakeapi.New(t)
	blocked := make(chan int64, 1)
	s := newSender(t, server, sender.Options{
		OnBlocked: func(_ context.Context, chatID int64) { blocked <- chatID },
	})

	server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Forbidden: bot was blocked by the user",
		Code:        http.StatusForbidden,
	})

	_, err := s.Send(t.Context(), testChatID, "текст", nil)
	if !errors.Is(err, sender.ErrUserBlocked) {
		t.Fatalf("error = %v, want ErrUserBlocked", err)
	}

	select {
	case chatID := <-blocked:
		if chatID != testChatID {
			t.Fatalf("blocked chat = %d, want %d", chatID, testChatID)
		}
	default:
		t.Fatal("blocked handler was not called")
	}

	if calls := server.CallsTo("sendMessage"); len(calls) != 1 {
		t.Fatalf("sendMessage calls = %d, want 1", len(calls))
	}
}

func TestSendWithoutBlockedHandlerStillFails(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Forbidden: user is deactivated",
		Code:        http.StatusForbidden,
	})

	if _, err := s.Send(t.Context(), otherChatID, "текст", nil); !errors.Is(err, sender.ErrUserBlocked) {
		t.Fatalf("error = %v, want ErrUserBlocked", err)
	}
}

func TestSetCommandsForbiddenIsNotABlockedUser(t *testing.T) {
	server := fakeapi.New(t)
	blocked := make(chan int64, 1)
	s := newSender(t, server, sender.Options{
		OnBlocked: func(_ context.Context, chatID int64) { blocked <- chatID },
	})

	server.FailNext(fakeapi.ScriptedError{
		Method:      "setMyCommands",
		Description: "Forbidden: bot is not a member of the channel chat",
		Code:        http.StatusForbidden,
	})

	err := s.SetCommands(t.Context(), []domain.Command{{Name: "start", Description: "Начать"}})
	if err == nil {
		t.Fatal("set commands succeeded on a forbidden answer")
	}
	if errors.Is(err, sender.ErrUserBlocked) {
		t.Fatalf("error = %v, want no ErrUserBlocked", err)
	}

	var apiErr *telegoapi.Error
	if !errors.As(err, &apiErr) || apiErr.ErrorCode != http.StatusForbidden {
		t.Fatalf("error = %v, want the forbidden api error", err)
	}
	if !strings.Contains(err.Error(), "setMyCommands") {
		t.Fatalf("error = %v, want the method name", err)
	}

	select {
	case chatID := <-blocked:
		t.Fatalf("blocked handler called for chat %d", chatID)
	default:
	}
}

func TestEditIgnoresBenignFailures(t *testing.T) {
	descriptions := map[string]string{
		"not modified": "Bad Request: message is not modified: specified new message content and reply markup " +
			"are the same as a current content and reply markup of the message",
		"not found": "Bad Request: message to edit not found",
		"cant edit": "Bad Request: message can't be edited",
	}

	for name, description := range descriptions {
		t.Run(name, func(t *testing.T) {
			server := fakeapi.New(t)
			s := newSender(t, server, sender.Options{})

			server.FailNext(fakeapi.ScriptedError{
				Method:      "editMessageText",
				Description: description,
				Code:        http.StatusBadRequest,
			})

			if err := s.Edit(t.Context(), testChatID, testMessageID, "текст", nil); err != nil {
				t.Fatalf("edit: %v", err)
			}
			if calls := server.CallsTo("editMessageText"); len(calls) != 1 {
				t.Fatalf("editMessageText calls = %d, want 1", len(calls))
			}
		})
	}
}

func TestEditReturnsOtherBadRequests(t *testing.T) {
	server := fakeapi.New(t)
	s := newSender(t, server, sender.Options{})

	server.FailNext(fakeapi.ScriptedError{
		Method:      "editMessageText",
		Description: "Bad Request: message text is empty",
		Code:        http.StatusBadRequest,
	})

	err := s.Edit(t.Context(), testChatID, testMessageID, "текст", nil)
	if err == nil {
		t.Fatal("edit succeeded on a bad request")
	}

	var apiErr *telegoapi.Error
	if !errors.As(err, &apiErr) || apiErr.ErrorCode != http.StatusBadRequest {
		t.Fatalf("error = %v, want the bad request error", err)
	}
	if !strings.Contains(err.Error(), "editMessageText") {
		t.Fatalf("error = %v, want the method name", err)
	}
}

func TestPerChatPacingDelaysOnlyThatChat(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	s := newSender(t, server, sender.Options{
		Now:             clock.Now,
		Sleep:           clock.Sleep,
		PerChatInterval: testPerChat,
		GlobalInterval:  globalTestInterval,
	})

	if _, err := s.Send(t.Context(), testChatID, "первое", nil); err != nil {
		t.Fatalf("first send: %v", err)
	}
	if _, err := s.Send(t.Context(), testChatID, "второе", nil); err != nil {
		t.Fatalf("second send: %v", err)
	}

	sleeps := clock.Sleeps()
	if len(sleeps) != 1 || sleeps[0] != testPerChat {
		t.Fatalf("sleeps to the same chat = %v, want one per-chat interval", sleeps)
	}

	if _, err := s.Send(t.Context(), otherChatID, "другое", nil); err != nil {
		t.Fatalf("send to another chat: %v", err)
	}

	sleeps = clock.Sleeps()
	if len(sleeps) != 2 || sleeps[1] != globalTestInterval {
		t.Fatalf("sleeps after another chat = %v, want the global interval only", sleeps)
	}
}

func TestGlobalPacingSpacesEveryChat(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	s := newSender(t, server, sender.Options{
		Now:             clock.Now,
		Sleep:           clock.Sleep,
		PerChatInterval: time.Millisecond,
		GlobalInterval:  globalSpacing,
	})

	for i, chatID := range []int64{testChatID, otherChatID, thirdChatID} {
		if _, err := s.Send(t.Context(), chatID, "напоминание", nil); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}

	sleeps := clock.Sleeps()
	if len(sleeps) != 2 || sleeps[0] != globalSpacing || sleeps[1] != globalSpacing {
		t.Fatalf("sleeps = %v, want the global interval before every send after the first", sleeps)
	}
}

func TestMaxWorkersOneKeepsSecondCallWaiting(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	entered := make(chan struct{}, 1)
	release := make(chan struct{})

	var (
		mu         sync.Mutex
		inSleep    int
		maxInSleep int
	)

	s := newSender(t, server, sender.Options{
		Now: clock.Now,
		Sleep: func(ctx context.Context, _ time.Duration) error {
			mu.Lock()
			inSleep++
			if inSleep > maxInSleep {
				maxInSleep = inSleep
			}
			mu.Unlock()

			select {
			case entered <- struct{}{}:
			default:
			}

			select {
			case <-release:
			case <-ctx.Done():
			}

			mu.Lock()
			inSleep--
			mu.Unlock()

			return ctx.Err()
		},
		MaxWorkers:      1,
		PerChatInterval: testPerChat,
		GlobalInterval:  time.Nanosecond,
	})

	if _, err := s.Send(t.Context(), testChatID, "первое", nil); err != nil {
		t.Fatalf("first send: %v", err)
	}

	pacedDone := make(chan error, 1)
	go func() {
		_, err := s.Send(t.Context(), testChatID, "второе", nil)
		pacedDone <- err
	}()

	<-entered
	clock.Advance(time.Hour)

	waitingDone := make(chan error, 1)
	go func() {
		_, err := s.Send(t.Context(), otherChatID, "третье", nil)
		waitingDone <- err
	}()

	close(release)

	if err := <-pacedDone; err != nil {
		t.Fatalf("paced send: %v", err)
	}
	if err := <-waitingDone; err != nil {
		t.Fatalf("waiting send: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if maxInSleep != 1 {
		t.Fatalf("concurrent sleeps = %d, want 1", maxInSleep)
	}

	calls := server.CallsTo("sendMessage")
	if len(calls) != 3 {
		t.Fatalf("sendMessage calls = %d, want 3", len(calls))
	}
	if calls[1].Body["chat_id"] != float64(testChatID) || calls[2].Body["chat_id"] != float64(otherChatID) {
		t.Fatalf("call order = %v, want the waiting call after the sleeping one", calls)
	}
}

func TestSleepErrorEndsCall(t *testing.T) {
	server := fakeapi.New(t)
	clock := newTestClock()
	ctx, cancel := context.WithCancel(t.Context())

	s := newSender(t, server, sender.Options{
		Now: clock.Now,
		Sleep: func(sleepCtx context.Context, _ time.Duration) error {
			cancel()
			<-sleepCtx.Done()

			return sleepCtx.Err()
		},
	})

	if _, err := s.Send(t.Context(), testChatID, "первое", nil); err != nil {
		t.Fatalf("first send: %v", err)
	}

	if _, err := s.Send(ctx, testChatID, "второе", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context cancellation", err)
	}

	if calls := server.CallsTo("sendMessage"); len(calls) != 1 {
		t.Fatalf("sendMessage calls = %d, want 1", len(calls))
	}
}
