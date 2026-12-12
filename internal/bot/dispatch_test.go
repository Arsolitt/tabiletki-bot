package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
)

func TestCancelInsideDialog(t *testing.T) {
	tb := newTestBot(t)
	openDialog(t, tb, tb.ChatID)

	tb.Do(tb.Cmd(tb.ChatID, "/cancel"))

	answer := lastSent(t, tb)
	if answer.Text != messages.CoreRU().CancelDone || len(answer.Reply) == 0 {
		t.Fatalf("cancel answer = %+v", answer)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestCancelWithoutDialog(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/cancel"))

	answer := lastSent(t, tb)
	if answer.Text != messages.CoreRU().CancelNothing || len(answer.Reply) == 0 {
		t.Fatalf("cancel answer = %+v", answer)
	}
}

func TestOnlyCancelIsCommandInsideDialog(t *testing.T) {
	var received []string

	steps := make(map[domain.DialogState]StepFunc)
	steps[domain.DialogMedName] = func(_ context.Context, msg telego.Message, _ domain.Dialog) error {
		received = append(received, msg.Text)

		return nil
	}

	tb := newTestBot(t, Routes{DialogSteps: steps})
	openDialog(t, tb, tb.ChatID)

	tb.Do(tb.Cmd(tb.ChatID, "/list"))
	tb.Do(tb.Say(tb.ChatID, messages.MenuSettings))

	if len(received) != 2 || received[0] != "/list" || received[1] != messages.MenuSettings {
		t.Fatalf("step received %v", received)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogMedName {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogMedName)
	}

	if sent := tb.Sent(); len(sent) != 0 {
		t.Fatalf("dialog step answers = %v, want none", sent)
	}
}

func TestNonPrivateChatIgnored(t *testing.T) {
	tb := newTestBot(t)

	update := tb.Say(tb.ChatID, "привет")
	update.Message.Chat.Type = "group"
	tb.Do(update)

	if calls := tb.Fake.Calls(); len(calls) != 0 {
		t.Fatalf("api calls = %v, want none", calls)
	}
}

func TestMessageFromNewChatStartsOnboarding(t *testing.T) {
	tb := newTestBot(t)
	ctx := context.Background()
	chat := int64(3001)

	if _, err := tb.Store.GetUser(ctx, chat); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("user before the first message = %v, want not found", err)
	}

	tb.Do(tb.Say(chat, "привет"))

	if got := userOf(t, tb, chat).ChatID; got != chat {
		t.Fatalf("touch created user %d, want %d", got, chat)
	}

	if state := dialogOf(t, tb, chat); state != domain.DialogOnboardTZ {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogOnboardTZ)
	}

	if sent := lastSent(t, tb); sent.Text != messages.CoreRU().OnboardIntro {
		t.Fatalf("answer = %q, want the onboarding intro", sent.Text)
	}
}

func TestBlockedUserIsRestored(t *testing.T) {
	tb := newTestBot(t)
	ctx := context.Background()

	if err := tb.Store.SetUserDeliveryStatus(ctx, tb.ChatID, domain.DeliveryBlocked, time.Now()); err != nil {
		t.Fatalf("block user: %v", err)
	}

	tb.Do(tb.Say(tb.ChatID, "привет"))

	if status := userOf(t, tb, tb.ChatID).DeliveryStatus; status != domain.DeliveryOK {
		t.Fatalf("delivery status = %q, want ok", status)
	}

	if triggers := tb.Triggers(); triggers != 1 {
		t.Fatalf("triggers = %d, want 1", triggers)
	}
}

func TestCallbackWithoutMessageIsStale(t *testing.T) {
	tb := newTestBot(t)

	update := telego.Update{
		UpdateID: incomingUpdateID,
		CallbackQuery: &telego.CallbackQuery{
			ID:   callbackQueryID,
			Data: messages.CBResetYes(),
		},
	}
	tb.Do(update)

	requireToasts(t, tb, messages.CoreRU().StaleButton)
	if edits := tb.Edits(); len(edits) != 0 {
		t.Fatalf("edits = %v, want none", edits)
	}
}

func TestUnknownCallbackPrefixIsStale(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Press(tb.ChatID, incomingMessageID, "zz:unknown"))

	requireToasts(t, tb, messages.CoreRU().StaleButton)
}

func TestUnknownDialogStateAnswersGeneric(t *testing.T) {
	tb := newTestBot(t)
	openDialog(t, tb, tb.ChatID)

	tb.Do(tb.Say(tb.ChatID, "неожиданный текст"))

	if text := lastSent(t, tb).Text; text != messages.CoreRU().GenericError {
		t.Fatalf("answer = %q, want the generic error", text)
	}

	if state := dialogOf(t, tb, tb.ChatID); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestMessageHandlerErrorAnswersGeneric(t *testing.T) {
	boom := errors.New("boom")

	tb := newTestBot(t, Routes{Commands: map[string]MessageFunc{
		"new": func(_ context.Context, _ telego.Message) error { return boom },
	}})

	err := tb.Dispatch(context.Background(), tb.Cmd(tb.ChatID, "/new"))
	if !errors.Is(err, boom) {
		t.Fatalf("dispatch error = %v, want boom", err)
	}

	if text := lastSent(t, tb).Text; text != messages.CoreRU().GenericError {
		t.Fatalf("answer = %q, want the generic error", text)
	}
}

func TestCallbackHandlerErrorAnswersGeneric(t *testing.T) {
	boom := errors.New("boom")

	tb := newTestBot(t, Routes{Callbacks: map[string]CallbackFunc{
		messages.PrefixMed: func(_ context.Context, _ telego.CallbackQuery, _ int64, _ int) error {
			return boom
		},
	}})

	err := tb.Dispatch(context.Background(), tb.Press(tb.ChatID, incomingMessageID, messages.CBMedList(0)))
	if !errors.Is(err, boom) {
		t.Fatalf("dispatch error = %v, want boom", err)
	}

	requireToasts(t, tb, messages.CoreRU().GenericError)
}

func TestMessagesOfOneChatAreSerialized(t *testing.T) {
	first := make(chan struct{})
	release := make(chan struct{})

	var second atomic.Bool

	steps := make(map[domain.DialogState]StepFunc)
	steps[domain.DialogMedName] = func(_ context.Context, msg telego.Message, _ domain.Dialog) error {
		if msg.Text != "one" {
			second.Store(true)

			return nil
		}

		close(first)

		select {
		case <-release:
		case <-time.After(barrierTimeout):
		}

		return nil
	}

	tb := newTestBot(t, Routes{DialogSteps: steps})
	openDialog(t, tb, tb.ChatID)

	go func() { _ = tb.Dispatch(context.Background(), tb.Say(tb.ChatID, "one")) }()
	<-first

	go func() { _ = tb.Dispatch(context.Background(), tb.Say(tb.ChatID, "two")) }()
	time.Sleep(shortPause)

	if second.Load() {
		t.Fatal("the second message ran while the first still held the chat lock")
	}

	close(release)
	waitFor(t, second.Load)
}

func TestDifferentChatsRunInParallel(t *testing.T) {
	arrived := make(chan int64, 2)
	release := make(chan struct{})

	steps := make(map[domain.DialogState]StepFunc)
	steps[domain.DialogMedName] = func(_ context.Context, msg telego.Message, _ domain.Dialog) error {
		arrived <- msg.Chat.ID

		select {
		case <-release:
		case <-time.After(barrierTimeout):
		}

		return nil
	}

	tb := newTestBot(t, Routes{DialogSteps: steps})

	firstChat := int64(2001)
	secondChat := int64(2002)
	for _, chat := range []int64{firstChat, secondChat} {
		tb.seedUser(chat)
		openDialog(t, tb, chat)
	}

	go func() { _ = tb.Dispatch(context.Background(), tb.Say(firstChat, "go")) }()
	go func() { _ = tb.Dispatch(context.Background(), tb.Say(secondChat, "go")) }()

	seen := make(map[int64]bool, 2)
	for range 2 {
		select {
		case chat := <-arrived:
			seen[chat] = true
		case <-time.After(barrierTimeout):
			t.Fatalf("only %v reached the step", seen)
		}
	}

	close(release)

	if !seen[firstChat] || !seen[secondChat] {
		t.Fatalf("chats that reached the step = %v", seen)
	}
}

func requireToasts(t *testing.T, tb *testBot, want ...string) {
	t.Helper()

	toasts := tb.Toasts()
	if len(toasts) != len(want) {
		t.Fatalf("toasts = %v, want %v", toasts, want)
	}

	for index, text := range want {
		if toasts[index] != text {
			t.Fatalf("toast %d = %q, want %q", index, toasts[index], text)
		}
	}
}

func openDialog(t *testing.T, tb *testBot, chatID int64) {
	t.Helper()

	state := domain.DialogMedName
	err := tb.Store.SaveDialog(context.Background(), domain.Dialog{ChatID: chatID, State: state}, time.Now())
	if err != nil {
		t.Fatalf("save dialog %q: %v", state, err)
	}
}

func TestCommandWithBotSuffixIsRecognised(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/help@tabiletki_test_bot"))

	if text := lastSent(t, tb).Text; !strings.HasPrefix(text, "/start") {
		t.Fatalf("answer = %q, want the help text", text)
	}
}

func TestBlockedErrorIsNotAnswered(t *testing.T) {
	tb := newTestBot(t, Routes{Commands: map[string]MessageFunc{
		"new": func(_ context.Context, _ telego.Message) error {
			return fmt.Errorf("send: %w", sender.ErrUserBlocked)
		},
	}})

	err := tb.Dispatch(context.Background(), tb.Cmd(tb.ChatID, "/new"))
	if !errors.Is(err, sender.ErrUserBlocked) {
		t.Fatalf("dispatch error = %v, want the blocked sentinel", err)
	}

	if sent := tb.Sent(); len(sent) != 0 {
		t.Fatalf("answers = %v, want none", sent)
	}
}

func TestMountRejectsDuplicates(t *testing.T) {
	tb := newTestBot(t)

	requirePanic(t, func() {
		tb.Mount(Routes{Commands: map[string]MessageFunc{
			"start": func(_ context.Context, _ telego.Message) error { return nil },
		}})
	})
}

func TestChatLocksAreReleased(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/start"))
	tb.Do(tb.Press(tb.ChatID, incomingMessageID, messages.CBSettingsZoneSearch()))

	if held := len(tb.locks.entries); held != 0 {
		t.Fatalf("lock entries = %d, want none", held)
	}
}

func requirePanic(t *testing.T, call func()) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Fatal("call did not panic")
		}
	}()

	call()
}
