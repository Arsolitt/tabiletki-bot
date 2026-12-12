package sender

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegoapi"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

var ErrUserBlocked = errors.New("user blocked the bot")

const (
	methodSendMessage     = "sendMessage"
	methodEditMessageText = "editMessageText"
	methodAnswerCallback  = "answerCallbackQuery"
	methodSetMyCommands   = "setMyCommands"

	benignNotModified  = "message is not modified"
	benignNotFound     = "message to edit not found"
	benignCantBeEdited = "message can't be edited"

	defaultPerChatInterval = time.Second
	defaultGlobalInterval  = 35 * time.Millisecond
	defaultMaxWorkers      = 4
	defaultMaxRetries      = 3
	defaultRetryAfter      = time.Second

	noChatID int64 = 0
)

type Options struct {
	OnBlocked       func(ctx context.Context, chatID int64)
	Sleep           func(ctx context.Context, d time.Duration) error
	Now             func() time.Time
	PerChatInterval time.Duration
	GlobalInterval  time.Duration
	MaxWorkers      int
	MaxRetries      int
}

type Sender struct {
	bot        *telego.Bot
	logger     *slog.Logger
	onBlocked  func(ctx context.Context, chatID int64)
	sleep      func(ctx context.Context, d time.Duration) error
	now        func() time.Time
	chats      map[int64]time.Time
	sem        chan struct{}
	globalNext time.Time
	mu         sync.Mutex
	perChat    time.Duration
	global     time.Duration
	maxRetries int
}

func New(bot *telego.Bot, opts Options, logger *slog.Logger) *Sender {
	if logger == nil {
		logger = slog.Default()
	}

	return &Sender{
		bot:        bot,
		logger:     logger,
		onBlocked:  opts.OnBlocked,
		sleep:      sleepOr(opts.Sleep),
		now:        nowOr(opts.Now),
		chats:      make(map[int64]time.Time),
		sem:        make(chan struct{}, intOr(opts.MaxWorkers, defaultMaxWorkers)),
		perChat:    durationOr(opts.PerChatInterval, defaultPerChatInterval),
		global:     durationOr(opts.GlobalInterval, defaultGlobalInterval),
		maxRetries: intOr(opts.MaxRetries, defaultMaxRetries),
	}
}

func (s *Sender) Send(ctx context.Context, chatID int64, text string, inline [][]domain.Button) (int, error) {
	return s.send(ctx, chatID, text, inlineMarkup(inline))
}

func (s *Sender) SendWithMenu(ctx context.Context, chatID int64, text string, menu [][]string) (int, error) {
	return s.send(ctx, chatID, text, menuMarkup(menu))
}

func (s *Sender) Edit(ctx context.Context, chatID int64, messageID int, text string, inline [][]domain.Button) error {
	params := &telego.EditMessageTextParams{
		ChatID:      telego.ChatID{ID: chatID},
		MessageID:   messageID,
		Text:        text,
		ReplyMarkup: &telego.InlineKeyboardMarkup{InlineKeyboard: keyboardRows(inline)},
	}

	_, err := s.perform(ctx, methodEditMessageText, chatID, true, func() (int, error) {
		_, editErr := s.bot.EditMessageText(ctx, params)
		if editErr != nil {
			return 0, editErr
		}

		return 0, nil
	})

	return err
}

func (s *Sender) AnswerCallback(ctx context.Context, callbackID, text string) error {
	params := &telego.AnswerCallbackQueryParams{CallbackQueryID: callbackID, Text: text}

	_, err := s.perform(ctx, methodAnswerCallback, noChatID, false, func() (int, error) {
		return 0, s.bot.AnswerCallbackQuery(ctx, params)
	})

	return err
}

func (s *Sender) SetCommands(ctx context.Context, cmds []domain.Command) error {
	commands := make([]telego.BotCommand, len(cmds))
	for i, cmd := range cmds {
		commands[i] = telego.BotCommand{Command: cmd.Name, Description: cmd.Description}
	}

	_, err := s.perform(ctx, methodSetMyCommands, noChatID, false, func() (int, error) {
		return 0, s.bot.SetMyCommands(ctx, &telego.SetMyCommandsParams{Commands: commands})
	})

	return err
}

func (s *Sender) send(ctx context.Context, chatID int64, text string, markup telego.ReplyMarkup) (int, error) {
	params := &telego.SendMessageParams{
		ChatID:      telego.ChatID{ID: chatID},
		Text:        text,
		ReplyMarkup: markup,
	}

	return s.perform(ctx, methodSendMessage, chatID, true, func() (int, error) {
		message, err := s.bot.SendMessage(ctx, params)
		if err != nil {
			return 0, err
		}

		return message.MessageID, nil
	})
}

func (s *Sender) perform(
	ctx context.Context,
	method string,
	chatID int64,
	paced bool,
	call func() (int, error),
) (int, error) {
	if err := s.acquire(ctx); err != nil {
		return 0, err
	}
	defer s.release()

	for attempt := 0; ; attempt++ {
		if err := s.paceIf(ctx, chatID, paced); err != nil {
			return 0, err
		}

		id, err := call()
		if err == nil {
			return id, nil
		}

		var apiErr *telegoapi.Error
		if !errors.As(err, &apiErr) {
			return 0, methodError(method, err)
		}
		if benignFailure(method, apiErr) {
			return 0, nil
		}
		if apiErr.ErrorCode == http.StatusForbidden {
			return 0, s.blocked(ctx, method, chatID, err, paced)
		}
		if apiErr.ErrorCode != http.StatusTooManyRequests {
			return 0, methodError(method, err)
		}
		if attempt == s.maxRetries {
			return 0, methodError(method, err)
		}
		if retryErr := s.waitRetry(ctx, method, chatID, paced, apiErr); retryErr != nil {
			return 0, retryErr
		}
	}
}

func (s *Sender) paceIf(ctx context.Context, chatID int64, paced bool) error {
	if !paced {
		return nil
	}

	return s.pace(ctx, chatID)
}

func (s *Sender) blocked(ctx context.Context, method string, chatID int64, apiErr error, paced bool) error {
	if !paced {
		return methodError(method, apiErr)
	}

	s.reportBlocked(ctx, chatID)

	return methodError(method, ErrUserBlocked)
}

func (s *Sender) waitRetry(
	ctx context.Context,
	method string,
	chatID int64,
	paced bool,
	apiErr *telegoapi.Error,
) error {
	delay := retryDelay(apiErr)
	s.logger.WarnContext(ctx, "telegram rate limit", "method", method, "chat_id", chatID, "wait", delay)

	if err := s.sleep(ctx, delay); err != nil {
		return err
	}

	if paced {
		s.rebase(chatID, delay)
	}

	return nil
}

func (s *Sender) acquire(ctx context.Context) error {
	select {
	case s.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Sender) release() {
	<-s.sem
}

func (s *Sender) pace(ctx context.Context, chatID int64) error {
	s.mu.Lock()
	now := s.now()
	next := now
	if s.globalNext.After(next) {
		next = s.globalNext
	}
	if chatNext := s.chats[chatID]; chatNext.After(next) {
		next = chatNext
	}
	s.globalNext = next.Add(s.global)
	s.chats[chatID] = next.Add(s.perChat)
	s.mu.Unlock()

	if delay := next.Sub(now); delay > 0 {
		return s.sleep(ctx, delay)
	}

	return nil
}

func (s *Sender) rebase(chatID int64, waited time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.chats[chatID] = later(s.chats[chatID].Add(-waited), now)
	s.globalNext = later(s.globalNext.Add(-waited), now)
}

func (s *Sender) reportBlocked(ctx context.Context, chatID int64) {
	if s.onBlocked == nil {
		return
	}

	s.logger.WarnContext(ctx, "telegram chat blocked the bot", "chat_id", chatID)
	s.onBlocked(ctx, chatID)
}

func inlineMarkup(rows [][]domain.Button) telego.ReplyMarkup {
	if rows == nil {
		return nil
	}

	return &telego.InlineKeyboardMarkup{InlineKeyboard: keyboardRows(rows)}
}

func menuMarkup(rows [][]string) telego.ReplyMarkup {
	keyboard := make([][]telego.KeyboardButton, len(rows))
	for i, row := range rows {
		buttons := make([]telego.KeyboardButton, len(row))
		for j, text := range row {
			buttons[j] = telego.KeyboardButton{Text: text}
		}
		keyboard[i] = buttons
	}

	return &telego.ReplyKeyboardMarkup{Keyboard: keyboard, IsPersistent: true, ResizeKeyboard: true}
}

func keyboardRows(rows [][]domain.Button) [][]telego.InlineKeyboardButton {
	keyboard := make([][]telego.InlineKeyboardButton, len(rows))
	for i, row := range rows {
		buttons := make([]telego.InlineKeyboardButton, len(row))
		for j, button := range row {
			buttons[j] = telego.InlineKeyboardButton{Text: button.Text, CallbackData: button.CallbackData}
		}
		keyboard[i] = buttons
	}

	return keyboard
}

func methodError(method string, err error) error {
	return fmt.Errorf("%s: %w", method, err)
}

func benignFailure(method string, apiErr *telegoapi.Error) bool {
	if method != methodEditMessageText || apiErr.ErrorCode != http.StatusBadRequest {
		return false
	}

	return strings.Contains(apiErr.Description, benignNotModified) ||
		strings.Contains(apiErr.Description, benignNotFound) ||
		strings.Contains(apiErr.Description, benignCantBeEdited)
}

func retryDelay(apiErr *telegoapi.Error) time.Duration {
	if apiErr.Parameters == nil || apiErr.Parameters.RetryAfter <= 0 {
		return defaultRetryAfter
	}

	return time.Duration(apiErr.Parameters.RetryAfter) * time.Second
}

func later(value, floor time.Time) time.Time {
	if value.Before(floor) {
		return floor
	}

	return value
}

func durationOr(value, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}

	return value
}

func intOr(value, fallback int) int {
	if value <= 0 {
		return fallback
	}

	return value
}

func sleepOr(sleep func(context.Context, time.Duration) error) func(context.Context, time.Duration) error {
	if sleep != nil {
		return sleep
	}

	return sleepContext
}

func nowOr(now func() time.Time) func() time.Time {
	if now != nil {
		return now
	}

	return time.Now
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
