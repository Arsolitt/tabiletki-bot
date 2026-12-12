package bot

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegohandler"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
)

type Deps struct {
	Bot     *telego.Bot
	Store   *storage.Store
	Sender  *sender.Sender
	Logger  *slog.Logger
	Trigger func()
}

type MessageFunc func(ctx context.Context, msg telego.Message) error

type CallbackFunc func(ctx context.Context, q telego.CallbackQuery, chatID int64, messageID int) error

type StepFunc func(ctx context.Context, msg telego.Message, d domain.Dialog) error

type Routes struct {
	Callbacks   map[string]CallbackFunc
	DialogSteps map[domain.DialogState]StepFunc
	Commands    map[string]MessageFunc
}

type Bot struct {
	bot       *telego.Bot
	store     *storage.Store
	sender    *sender.Sender
	logger    *slog.Logger
	triggerFn func()
	nowFn     func() time.Time
	routes    Routes
	locks     *keyedLocks
	texts     messages.CoreTexts
}

func New(deps Deps) *Bot {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	b := &Bot{
		bot:       deps.Bot,
		store:     deps.Store,
		sender:    deps.Sender,
		logger:    logger,
		triggerFn: deps.Trigger,
		nowFn:     time.Now,
		routes: Routes{
			Callbacks:   map[string]CallbackFunc{},
			DialogSteps: make(map[domain.DialogState]StepFunc),
			Commands:    map[string]MessageFunc{},
		},
		locks: newKeyedLocks(),
		texts: messages.CoreRU(),
	}
	b.Mount(coreRoutes(b))

	return b
}

func (b *Bot) Mount(r Routes) {
	for prefix, handler := range r.Callbacks {
		if _, exists := b.routes.Callbacks[prefix]; exists {
			panic("bot: duplicate callback prefix " + prefix)
		}

		b.routes.Callbacks[prefix] = handler
	}

	for state, handler := range r.DialogSteps {
		if _, exists := b.routes.DialogSteps[state]; exists {
			panic("bot: duplicate dialog state " + string(state))
		}

		b.routes.DialogSteps[state] = handler
	}

	for name, handler := range r.Commands {
		if _, exists := b.routes.Commands[name]; exists {
			panic("bot: duplicate command " + name)
		}

		b.routes.Commands[name] = handler
	}
}

func (b *Bot) Handler(updates <-chan telego.Update) (*telegohandler.BotHandler, error) {
	handler, err := telegohandler.NewBotHandler(b.bot, updates, telegohandler.WithErrorHandler(b.onHandlerError))
	if err != nil {
		return nil, err
	}

	handler.HandleMessage(func(ctx *telegohandler.Context, msg telego.Message) error {
		return b.handleMessage(ctx, msg)
	})

	for _, prefix := range b.callbackPrefixes() {
		handler.HandleCallbackQuery(func(ctx *telegohandler.Context, q telego.CallbackQuery) error {
			return b.handleCallback(ctx, q)
		}, telegohandler.CallbackDataPrefix(prefix))
	}

	handler.HandleCallbackQuery(func(ctx *telegohandler.Context, q telego.CallbackQuery) error {
		return b.toast(ctx, q.ID, b.texts.StaleButton)
	}, telegohandler.AnyCallbackQuery())

	return handler, nil
}

func (b *Bot) Dispatch(ctx context.Context, update telego.Update) error {
	switch {
	case update.Message != nil:
		err := b.handleMessage(ctx, *update.Message)
		b.logFailure(ctx, update.UpdateID, update.Message.Chat.ID, err)

		return err
	case update.CallbackQuery != nil:
		updateChat := b.updateChatID(update)
		err := b.handleCallback(ctx, *update.CallbackQuery)
		b.logFailure(ctx, update.UpdateID, updateChat, err)

		return err
	default:
		return nil
	}
}

func (b *Bot) onHandlerError(ctx *telegohandler.Context, update telego.Update, err error) {
	b.logFailure(ctx, update.UpdateID, b.updateChatID(update), err)
}

func (b *Bot) callbackPrefixes() []string {
	prefixes := make([]string, 0, len(b.routes.Callbacks))
	for prefix := range b.routes.Callbacks {
		prefixes = append(prefixes, prefix)
	}

	slices.Sort(prefixes)

	return prefixes
}

func (b *Bot) updateChatID(update telego.Update) int64 {
	switch {
	case update.Message != nil:
		return update.Message.Chat.ID
	case update.CallbackQuery != nil && update.CallbackQuery.Message != nil &&
		update.CallbackQuery.Message.IsAccessible():
		return update.CallbackQuery.Message.GetChat().ID
	default:
		return 0
	}
}

func (b *Bot) logFailure(ctx context.Context, updateID int, chatID int64, err error) {
	if err == nil {
		return
	}

	b.logger.ErrorContext(ctx, "update failed", "update_id", updateID, "chat_id", chatID, "error", err)
}
