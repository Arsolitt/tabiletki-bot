package bot

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
)

const (
	commandCancel       = "cancel"
	commandSlash        = "/"
	commandAt           = '@'
	entityCommandOffset = 0
)

type answeredCallbackKey struct{}

func (b *Bot) handleMessage(ctx context.Context, msg telego.Message) error {
	if msg.Chat.Type != telego.ChatTypePrivate {
		return nil
	}

	chatID := msg.Chat.ID
	unlock := b.locks.lock(chatID)
	defer unlock()

	if err := b.touch(ctx, chatID); err != nil {
		return b.messageFailure(ctx, chatID, err)
	}

	cmd := commandOf(msg)
	if cmd == commandCancel {
		return b.messageFailure(ctx, chatID, b.cancel(ctx, chatID))
	}

	dialog, err := b.store.GetDialog(ctx, chatID)
	if err != nil {
		return b.messageFailure(ctx, chatID, err)
	}

	if dialog.State != domain.DialogIdle {
		return b.messageFailure(ctx, chatID, b.runStep(ctx, msg, dialog))
	}

	return b.messageFailure(ctx, chatID, b.runCommand(ctx, msg, cmd))
}

func (b *Bot) handleCallback(ctx context.Context, q telego.CallbackQuery) error {
	if q.Message == nil || !q.Message.IsAccessible() {
		return b.stale(ctx, q.ID)
	}

	chatID := q.Message.GetChat().ID
	messageID := q.Message.GetMessageID()

	unlock := b.locks.lock(chatID)
	defer unlock()

	if err := b.touch(ctx, chatID); err != nil {
		return b.callbackFailure(ctx, q.ID, err)
	}

	prefix, ok := messages.PrefixOf(q.Data)
	if !ok {
		return b.stale(ctx, q.ID)
	}

	handler, ok := b.routes.Callbacks[prefix]
	if !ok {
		return b.stale(ctx, q.ID)
	}

	answered := false
	ctx = context.WithValue(ctx, answeredCallbackKey{}, &answered)

	if err := handler(ctx, q, chatID, messageID); err != nil {
		return b.callbackFailure(ctx, q.ID, err)
	}

	if answered {
		return nil
	}

	return b.toast(ctx, q.ID, "")
}

func (b *Bot) runStep(ctx context.Context, msg telego.Message, d domain.Dialog) error {
	step, ok := b.routes.DialogSteps[d.State]
	if !ok {
		if err := b.clearDialog(ctx, msg.Chat.ID); err != nil {
			return err
		}

		return b.sendPlain(ctx, msg.Chat.ID, b.texts.GenericError)
	}

	return step(ctx, msg, d)
}

func (b *Bot) runCommand(ctx context.Context, msg telego.Message, cmd string) error {
	if cmd == "" {
		label, ok := messages.MenuCommand(msg.Text)
		if !ok {
			return b.sendMenu(ctx, msg.Chat.ID, b.texts.UnknownText)
		}

		cmd = label
	}

	if handler, ok := b.routes.Commands[cmd]; ok {
		return handler(ctx, msg)
	}

	return b.sendPlain(ctx, msg.Chat.ID, b.texts.UnknownCommand)
}

func (b *Bot) touch(ctx context.Context, chatID int64) error {
	user, err := b.store.GetUser(ctx, chatID)
	if errors.Is(err, domain.ErrNotFound) {
		user, err = b.store.TouchUser(ctx, chatID, b.now())
	}

	if err != nil {
		return err
	}

	if user.DeliveryStatus != domain.DeliveryBlocked {
		return nil
	}

	if err := b.store.SetUserDeliveryStatus(ctx, chatID, domain.DeliveryOK, b.now()); err != nil {
		return err
	}

	b.trigger()

	return nil
}

func (b *Bot) messageFailure(ctx context.Context, chatID int64, err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, sender.ErrUserBlocked) {
		return err
	}

	if sendErr := b.sendPlain(ctx, chatID, b.texts.GenericError); sendErr != nil {
		return errors.Join(err, sendErr)
	}

	return err
}

func (b *Bot) callbackFailure(ctx context.Context, callbackID string, err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, sender.ErrUserBlocked) {
		return err
	}

	if toastErr := b.toast(ctx, callbackID, b.texts.GenericError); toastErr != nil {
		return errors.Join(err, toastErr)
	}

	return err
}

func (b *Bot) stale(ctx context.Context, callbackID string) error {
	return b.toast(ctx, callbackID, b.texts.StaleButton)
}

func commandOf(msg telego.Message) string {
	if len(msg.Entities) == 0 {
		return ""
	}

	entity := msg.Entities[0]
	if entity.Type != telego.EntityTypeBotCommand || entity.Offset != entityCommandOffset ||
		entity.Length <= 0 || entity.Length > len(msg.Text) {
		return ""
	}

	cmd := strings.ToLower(strings.TrimPrefix(msg.Text[:entity.Length], commandSlash))
	if index := strings.IndexByte(cmd, commandAt); index >= 0 {
		cmd = cmd[:index]
	}

	return cmd
}

type keyedLocks struct {
	entries map[int64]*keyedLock
	mu      sync.Mutex
}

type keyedLock struct {
	mu   sync.Mutex
	refs int
}

func newKeyedLocks() *keyedLocks {
	return &keyedLocks{entries: make(map[int64]*keyedLock)}
}

func (k *keyedLocks) lock(id int64) func() {
	k.mu.Lock()

	entry, ok := k.entries[id]
	if !ok {
		entry = &keyedLock{}
		k.entries[id] = entry
	}

	entry.refs++
	k.mu.Unlock()

	entry.mu.Lock()

	return func() {
		entry.mu.Unlock()

		k.mu.Lock()
		entry.refs--

		if entry.refs == 0 {
			delete(k.entries, id)
		}

		k.mu.Unlock()
	}
}
