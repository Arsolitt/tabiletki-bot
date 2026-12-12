package bot

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/testutil/fakeapi"
)

const (
	answerChatID      int64 = 3101
	answerLeadMinutes int   = 5
	answerMedHour     int   = 9
)

func TestOnboardingByButtonsAnswersEveryPress(t *testing.T) {
	tb := newTestBot(t)
	chat := answerChatID

	tb.NewUser(chat)
	tb.Do(tb.Say(chat, "привет"))
	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardZone(fixtureZone)))
	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardZoneConfirm(fixtureZone)))
	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardLead(answerLeadMinutes)))

	requireToasts(t, tb, "", "", "")

	user := userOf(t, tb, chat)
	if user.Timezone != fixtureZone || user.DefaultLeadMinutes != answerLeadMinutes {
		t.Fatalf(
			"stored settings = %q/%d, want %q/%d",
			user.Timezone, user.DefaultLeadMinutes, fixtureZone, answerLeadMinutes,
		)
	}

	if state := dialogOf(t, tb, chat); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}

	if sent := lastSent(t, tb); sent.Text != messages.CoreRU().OnboardDone || len(sent.Reply) == 0 {
		t.Fatalf("onboarding finish = %+v", sent)
	}
}

func TestSuccessfulCallbackWithoutToastIsAnsweredOnce(t *testing.T) {
	t.Run("onboarding search", func(t *testing.T) {
		tb := newTestBot(t)
		chat := answerChatID

		tb.Do(tb.Say(chat, "привет"))
		assertAnsweredOnce(t, tb, chat, messages.CBOnboardZoneSearch(), domain.DialogOnboardTZSearch)

		if text := lastEdit(t, tb).Text; text != messages.CoreRU().ZoneSearchPrompt {
			t.Fatalf("search prompt = %q, want %q", text, messages.CoreRU().ZoneSearchPrompt)
		}
	})

	t.Run("settings zone", func(t *testing.T) {
		tb := newTestBot(t)

		assertAnsweredOnce(t, tb, tb.ChatID, messages.CBSettingsZone(), domain.DialogSettingsTZ)

		if text := lastEdit(t, tb).Text; text != messages.CoreRU().ZonePrompt {
			t.Fatalf("zone prompt = %q, want %q", text, messages.CoreRU().ZonePrompt)
		}
	})

	t.Run("reset keeps everything", func(t *testing.T) {
		tb := newTestBot(t)

		tb.Do(tb.Cmd(tb.ChatID, "/reset"))
		assertAnsweredOnce(t, tb, tb.ChatID, messages.CBResetNo(), domain.DialogIdle)

		if text := lastSent(t, tb).Text; text != messages.CoreRU().CancelDone {
			t.Fatalf("reset answer = %q, want %q", text, messages.CoreRU().CancelDone)
		}
	})

	t.Run("medication list page", func(t *testing.T) {
		tb := newTestBot(t)
		tb.Mount(tb.MedRoutes())

		assertAnsweredOnce(t, tb, tb.ChatID, messages.CBMedList(mwLegacyPage), domain.DialogIdle)

		if text := lastEdit(t, tb).Text; text != messages.WizardRU().ListEmpty {
			t.Fatalf("list screen = %q, want %q", text, messages.WizardRU().ListEmpty)
		}
	})

	t.Run("wizard abort", func(t *testing.T) {
		tb := newTestBot(t)
		tb.Mount(tb.MedRoutes())

		tb.Do(tb.Cmd(tb.ChatID, "/new"))
		assertAnsweredOnce(t, tb, tb.ChatID, messages.CBWizardAbort(), domain.DialogIdle)

		if text := lastSent(t, tb).Text; text != messages.CoreRU().CancelDone {
			t.Fatalf("abort answer = %q, want %q", text, messages.CoreRU().CancelDone)
		}
	})
}

func assertAnsweredOnce(t *testing.T, tb *testBot, chat int64, data string, wantState domain.DialogState) {
	t.Helper()

	tb.Do(tb.Press(chat, incomingMessageID, data))

	requireToasts(t, tb, "")

	if state := dialogOf(t, tb, chat); state != wantState {
		t.Fatalf("dialog state = %q, want %q", state, wantState)
	}
}

func TestCallbackWithToastIsNotAnsweredTwice(t *testing.T) {
	tb := mwNewBot(t)
	med := tb.SeedMed(domain.Medication{
		Name:       mwMedName,
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: domain.LocalTime{Hour: answerMedHour}}},
	})

	tb.Do(tb.Press(tb.ChatID, incomingMessageID, messages.CBMedPause(med.ID)))

	requireToasts(t, tb, messages.WizardRU().PausedToast)

	if stored := tb.Med(med.ID); stored.Status != domain.MedStatusPaused {
		t.Fatalf("status = %q, want paused", stored.Status)
	}
}

func TestCallbackFailureIsAnsweredOnce(t *testing.T) {
	boom := errors.New("boom")

	tb := newTestBot(t, Routes{Callbacks: map[string]CallbackFunc{
		messages.PrefixWizard: func(_ context.Context, _ telego.CallbackQuery, _ int64, _ int) error {
			return boom
		},
	}})

	err := tb.Dispatch(
		context.Background(),
		tb.Press(tb.ChatID, incomingMessageID, messages.CBWizardAbort()),
	)
	if !errors.Is(err, boom) {
		t.Fatalf("dispatch error = %v, want boom", err)
	}

	requireToasts(t, tb, messages.CoreRU().GenericError)
}

func TestStaleCallbackIsAnsweredOnce(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Press(tb.ChatID, incomingMessageID, "zz:unknown"))

	requireToasts(t, tb, messages.CoreRU().StaleButton)
}

func TestCallbackAnswerFailureIsReturned(t *testing.T) {
	tb := newTestBot(t)

	tb.Fake.FailNext(fakeapi.ScriptedError{
		Method:      methodAnswerCallback,
		Code:        http.StatusBadRequest,
		Description: "Bad Request: broken answer",
	})

	err := tb.Dispatch(
		context.Background(),
		tb.Press(tb.ChatID, incomingMessageID, messages.CBSettingsZone()),
	)
	if err == nil {
		t.Fatal("a failed callback answer was not reported")
	}

	if toasts := tb.Toasts(); len(toasts) != 1 {
		t.Fatalf("answer calls = %v, want one attempt", toasts)
	}
}
