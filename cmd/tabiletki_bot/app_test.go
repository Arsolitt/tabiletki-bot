package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/config"
	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/scheduler"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/testutil/fakeapi"
)

const (
	methodGetMe           = "getMe"
	methodSetMyCommands   = "setMyCommands"
	methodSendMessage     = "sendMessage"
	methodEditMessageText = "editMessageText"
	methodAnswerCallback  = "answerCallbackQuery"
	fieldCommands         = "commands"
	fieldReplyMarkup      = "reply_markup"
	fieldInlineKeyboard   = "inline_keyboard"
	fieldText             = "text"
	fieldCallbackData     = "callback_data"

	testTick                  = 20 * time.Millisecond
	testBackupInterval        = time.Hour
	testBackupKeep            = 3
	testHTTPTimeout           = time.Second
	testWaitTimeout           = 5 * time.Second
	testPollInterval          = 5 * time.Millisecond
	testHTTPAddr              = "127.0.0.1:0"
	testCommandsCount         = 9
	testChatID          int64 = 1001
	testMessageID             = 1
	testCallbackID            = "callback"
	testLeadMinutes           = 15
	testMoscowOffset          = 3 * 60 * 60
	testMorningHour           = 8
	testIntakeClock           = "09:00"
	testMedName               = "Aspirin"
	testNoteText              = "after meal"
	testReminderAdvance       = 45 * time.Minute
	testZone                  = "Europe/Moscow"
)

func TestAppBootAndShutdown(t *testing.T) {
	fake := fakeapi.New(t)
	cfg := testConfig(t, fake.URL())
	app := e2eNewApp(t, cfg, newFixedClock(testMorning()).Now)
	run := e2eRunApp(t, app)

	addr := e2eWaitAddr(t, app)
	e2eWaitStatus(t, "http://"+addr+"/readyz", http.StatusOK)
	e2eWaitStatus(t, "http://"+addr+"/healthz", http.StatusOK)

	if got := len(fake.CallsTo(methodGetMe)); got != 1 {
		t.Fatalf("getMe calls = %d, want 1", got)
	}

	commands := fake.CallsTo(methodSetMyCommands)
	if len(commands) != 1 {
		t.Fatalf("setMyCommands calls = %d, want 1", len(commands))
	}

	list, ok := commands[0].Body[fieldCommands].([]any)
	if !ok || len(list) != testCommandsCount {
		t.Fatalf("commands = %v, want %d entries", commands[0].Body[fieldCommands], testCommandsCount)
	}

	if err := run.stop(); err != nil {
		t.Fatalf("run returned error: %v", err)
	}

	if err := app.store.Ping(context.Background()); err == nil {
		t.Fatal("storage is still open after shutdown")
	}
}

func TestAppRejectsWrongToken(t *testing.T) {
	fake := fakeapi.New(t)
	fake.FailNext(fakeapi.ScriptedError{Method: methodGetMe, Code: http.StatusUnauthorized})

	_, err := New(
		context.Background(),
		testConfig(t, fake.URL()),
		e2eLogger(),
		testOptions(newFixedClock(testMorning()).Now),
	)
	if err == nil {
		t.Fatal("New succeeded with a rejected token")
	}

	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("error = %v, want the 401 code", err)
	}
}

func TestAppSurvivesTelegramOutageAtStart(t *testing.T) {
	fake := fakeapi.New(t)
	fake.FailNext(fakeapi.ScriptedError{Method: methodGetMe, Code: http.StatusInternalServerError})

	app, err := New(
		context.Background(),
		testConfig(t, fake.URL()),
		e2eLogger(),
		testOptions(newFixedClock(testMorning()).Now),
	)
	if err != nil {
		t.Fatalf("New failed on a transient getMe error: %v", err)
	}

	if err := app.store.Close(); err != nil {
		t.Fatalf("close storage: %v", err)
	}
}

func TestAppMedicationReminderRoundTrip(t *testing.T) {
	fake := fakeapi.New(t)
	clock := newFixedClock(testMorning())
	app := e2eNewApp(t, testConfig(t, fake.URL()), clock.Now)
	e2eSeedUser(t, app)
	run := e2eRunApp(t, app)

	addr := e2eWaitAddr(t, app)
	e2eWaitStatus(t, "http://"+addr+"/healthz", http.StatusOK)

	pusher := &updatePusher{}

	pusher.message(fake, messages.MenuAddMed)
	e2eWaitCalls(t, fake, methodSendMessage, 1)

	pusher.message(fake, testMedName)
	e2eWaitCalls(t, fake, methodSendMessage, 2)

	pusher.press(fake, testMessageID, messages.CBWizardSkip())
	e2eWaitCalls(t, fake, methodEditMessageText, 1)

	pusher.message(fake, testIntakeClock)
	e2eWaitCalls(t, fake, methodSendMessage, 3)

	pusher.press(fake, testMessageID, messages.CBWizardTimesDone())
	e2eWaitCalls(t, fake, methodEditMessageText, 2)

	pusher.press(fake, testMessageID, messages.CBWizardDaysAll())
	e2eWaitCalls(t, fake, methodEditMessageText, 3)

	pusher.press(fake, testMessageID, messages.CBWizardSkip())
	e2eWaitCalls(t, fake, methodEditMessageText, 4)

	pusher.press(fake, testMessageID, messages.CBWizardSkip())
	e2eWaitCalls(t, fake, methodEditMessageText, 5)

	pusher.press(fake, testMessageID, messages.CBWizardLeadDefault())
	e2eWaitCalls(t, fake, methodEditMessageText, 6)

	pusher.press(fake, testMessageID, messages.CBWizardSave())
	e2eWaitMedications(t, app, 1)

	clock.Advance(testReminderAdvance)

	data := e2eWaitConfirm(t, fake)

	action, err := messages.ParseReminder(data)
	if err != nil {
		t.Fatalf("parse reminder callback %q: %v", data, err)
	}

	reminder := e2eWaitReminder(t, app, action.MsgID)

	pusher.press(fake, reminder.TelegramMessageID, data)
	e2eWaitCalls(t, fake, methodAnswerCallback, 1)
	e2eWaitTakenEdit(t, fake)

	if err := run.stop(); err != nil {
		t.Fatalf("run returned error: %v", err)
	}
}

func TestAppBlockedChatIsMarked(t *testing.T) {
	fake := fakeapi.New(t)
	app := e2eNewApp(t, testConfig(t, fake.URL()), newFixedClock(testMorning()).Now)
	e2eSeedUser(t, app)
	e2eRunApp(t, app)

	addr := e2eWaitAddr(t, app)
	e2eWaitStatus(t, "http://"+addr+"/healthz", http.StatusOK)

	fake.FailNext(fakeapi.ScriptedError{Method: methodSendMessage, Code: http.StatusForbidden})

	pusher := &updatePusher{}
	pusher.message(fake, messages.MenuAddMed)

	e2eWaitDelivery(t, app, domain.DeliveryBlocked)
}

func TestAppHealthRequiresFreshTick(t *testing.T) {
	fake := fakeapi.New(t)
	gate := newGatedClock(testMorning())
	t.Cleanup(gate.Release)

	app := e2eNewApp(t, testConfig(t, fake.URL()), gate.Now)
	e2eRunApp(t, app)

	addr := e2eWaitAddr(t, app)
	e2eWaitStatus(t, "http://"+addr+"/healthz", http.StatusServiceUnavailable)

	gate.Release()

	e2eWaitStatus(t, "http://"+addr+"/healthz", http.StatusOK)
}

func TestAppShutdownKeepsWizardDialog(t *testing.T) {
	fake := fakeapi.New(t)
	clock := newFixedClock(testMorning())
	cfg := testConfig(t, fake.URL())

	app := e2eNewApp(t, cfg, clock.Now)
	e2eSeedUser(t, app)
	run := e2eRunApp(t, app)

	addr := e2eWaitAddr(t, app)
	e2eWaitStatus(t, "http://"+addr+"/healthz", http.StatusOK)

	pusher := &updatePusher{}

	pusher.message(fake, messages.MenuAddMed)
	e2eWaitCalls(t, fake, methodSendMessage, 1)

	pusher.message(fake, testMedName)
	e2eWaitCalls(t, fake, methodSendMessage, 2)

	e2eWaitDialog(t, app, domain.DialogMedNote)

	if err := run.stop(); err != nil {
		t.Fatalf("first run returned error: %v", err)
	}

	nextFake := fakeapi.New(t)
	nextCfg := cfg
	nextCfg.TelegramAPIURL = nextFake.URL()

	next := e2eNewApp(t, nextCfg, clock.Now)
	nextRun := e2eRunApp(t, next)

	nextAddr := e2eWaitAddr(t, next)
	e2eWaitStatus(t, "http://"+nextAddr+"/healthz", http.StatusOK)

	nextPusher := &updatePusher{}
	nextPusher.message(nextFake, testNoteText)
	e2eWaitCalls(t, nextFake, methodSendMessage, 1)

	e2eWaitDialog(t, next, domain.DialogMedTimes)

	if err := nextRun.stop(); err != nil {
		t.Fatalf("second run returned error: %v", err)
	}
}

type appRun struct {
	cancel context.CancelFunc
	done   chan error
	err    error
	once   sync.Once
}

func e2eRunApp(t *testing.T, app *App) *appRun {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	run := &appRun{cancel: cancel, done: make(chan error, 1)}

	go func() {
		run.done <- app.Run(ctx)
	}()

	t.Cleanup(func() {
		_ = run.stop()
	})

	return run
}

func (r *appRun) stop() error {
	r.once.Do(func() {
		r.cancel()

		select {
		case r.err = <-r.done:
		case <-time.After(testWaitTimeout):
			r.err = errors.New("app run did not stop")
		}
	})

	return r.err
}

type fixedClock struct {
	now time.Time
	mu  sync.Mutex
}

func newFixedClock(at time.Time) *fixedClock {
	return &fixedClock{now: at}
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

type gatedClock struct {
	now     time.Time
	release chan struct{}
	once    sync.Once
}

func newGatedClock(at time.Time) *gatedClock {
	return &gatedClock{now: at, release: make(chan struct{})}
}

func (c *gatedClock) Now() time.Time {
	<-c.release

	return c.now
}

func (c *gatedClock) Release() {
	c.once.Do(func() {
		close(c.release)
	})
}

type updatePusher struct {
	next int
}

func (p *updatePusher) message(fake *fakeapi.Server, text string) {
	p.next++
	fake.PushUpdate(telego.Update{
		UpdateID: p.next,
		Message: &telego.Message{
			From:      &telego.User{ID: testChatID, FirstName: "Tester"},
			Chat:      telego.Chat{ID: testChatID, Type: telego.ChatTypePrivate},
			Text:      text,
			MessageID: testMessageID,
		},
	})
}

func (p *updatePusher) press(fake *fakeapi.Server, messageID int, data string) {
	p.next++
	fake.PushUpdate(telego.Update{
		UpdateID: p.next,
		CallbackQuery: &telego.CallbackQuery{
			ID:   testCallbackID,
			From: telego.User{ID: testChatID, FirstName: "Tester"},
			Message: &telego.Message{
				MessageID: messageID,
				Date:      time.Now().Unix(),
				Chat:      telego.Chat{ID: testChatID, Type: telego.ChatTypePrivate},
			},
			Data: data,
		},
	})
}

func testConfig(t *testing.T, apiURL string) config.Config {
	t.Helper()

	dir := t.TempDir()

	return config.Config{
		BotToken:       fakeapi.Token,
		TelegramAPIURL: apiURL,
		DBPath:         filepath.Join(dir, "app.db"),
		BackupDir:      filepath.Join(dir, "backups"),
		HTTPAddr:       testHTTPAddr,
		LogLevel:       "info",
		SchedulerTick:  testTick,
		BackupKeep:     testBackupKeep,
	}
}

func testOptions(clock func() time.Time) Options {
	return Options{
		Scheduler: scheduler.Options{
			Clock:        clock,
			TickInterval: testTick,
			Horizon:      time.Hour,
		},
		BackupInterval: testBackupInterval,
		senderOptions: sender.Options{
			PerChatInterval: time.Nanosecond,
			GlobalInterval:  time.Nanosecond,
		},
	}
}

func e2eLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func e2eNewApp(t *testing.T, config config.Config, clock func() time.Time) *App {
	t.Helper()

	app, err := New(context.Background(), config, e2eLogger(), testOptions(clock))
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	return app
}

func e2eSeedUser(t *testing.T, app *App) {
	t.Helper()

	ctx := context.Background()

	if _, err := app.store.TouchUser(ctx, testChatID, time.Now()); err != nil {
		t.Fatalf("touch user: %v", err)
	}

	if err := app.store.UpdateUserSettings(ctx, testChatID, testZone, testLeadMinutes, time.Now()); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	if err := app.store.DeleteDialog(ctx, testChatID); err != nil {
		t.Fatalf("delete dialog: %v", err)
	}
}

func testMorning() time.Time {
	zone := time.FixedZone("MSK", testMoscowOffset)

	return time.Date(2026, time.March, 5, testMorningHour, 0, 0, 0, zone)
}

func e2eWaitAddr(t *testing.T, app *App) string {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		if addr := app.HealthAddr(); addr != testHTTPAddr {
			return addr
		}

		time.Sleep(testPollInterval)
	}

	t.Fatal("health server did not bind an address")

	return ""
}

func e2eStatus(url string) int {
	client := &http.Client{Timeout: testHTTPTimeout}

	response, err := client.Get(url)
	if err != nil {
		return 0
	}

	defer func() {
		_ = response.Body.Close()
	}()

	_, _ = io.Copy(io.Discard, response.Body)

	return response.StatusCode
}

func e2eWaitStatus(t *testing.T, url string, want int) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)
	status := 0

	for time.Now().Before(deadline) {
		status = e2eStatus(url)
		if status == want {
			return
		}

		time.Sleep(testPollInterval)
	}

	t.Fatalf("GET %s: status %d, want %d", url, status, want)
}

func e2eWaitCalls(t *testing.T, fake *fakeapi.Server, method string, want int) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		if len(fake.CallsTo(method)) >= want {
			return
		}

		time.Sleep(testPollInterval)
	}

	t.Fatalf("%s calls = %d, want at least %d", method, len(fake.CallsTo(method)), want)
}

func e2eWaitMedications(t *testing.T, app *App, want int) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)
	count := 0

	for time.Now().Before(deadline) {
		current, err := app.store.CountMedications(context.Background(), testChatID)
		if err != nil {
			t.Fatalf("count medications: %v", err)
		}

		count = current
		if count == want {
			return
		}

		time.Sleep(testPollInterval)
	}

	t.Fatalf("medications = %d, want %d", count, want)
}

func e2eWaitDelivery(t *testing.T, app *App, want domain.UserDeliveryStatus) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		user, err := app.store.GetUser(context.Background(), testChatID)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}

		if user.DeliveryStatus == want {
			return
		}

		time.Sleep(testPollInterval)
	}

	t.Fatalf("delivery status never became %s", want)
}

func e2eWaitDialog(t *testing.T, app *App, want domain.DialogState) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		dialog, err := app.store.GetDialog(context.Background(), testChatID)
		if err != nil {
			t.Fatalf("get dialog: %v", err)
		}

		if dialog.State == want {
			return
		}

		time.Sleep(testPollInterval)
	}

	t.Fatalf("dialog never reached %s", want)
}

func e2eWaitConfirm(t *testing.T, fake *fakeapi.Server) string {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		for _, call := range fake.CallsTo(methodSendMessage) {
			if data, ok := e2eConfirmData(call); ok {
				return data
			}
		}

		time.Sleep(testPollInterval)
	}

	t.Fatal("no reminder with a confirm button was sent")

	return ""
}

func e2eConfirmData(call fakeapi.Call) (string, bool) {
	markup, ok := call.Body[fieldReplyMarkup].(map[string]any)
	if !ok {
		return "", false
	}

	rows, ok := markup[fieldInlineKeyboard].([]any)
	if !ok {
		return "", false
	}

	for _, rawRow := range rows {
		row, ok := rawRow.([]any)
		if !ok {
			continue
		}

		for _, rawButton := range row {
			button, ok := rawButton.(map[string]any)
			if !ok {
				continue
			}

			text, _ := button[fieldText].(string)
			if !strings.HasPrefix(text, "✅") {
				continue
			}

			data, _ := button[fieldCallbackData].(string)
			if data == "" {
				continue
			}

			return data, true
		}
	}

	return "", false
}

func e2eWaitReminder(t *testing.T, app *App, id int64) domain.ReminderMessage {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		message, err := app.store.GetReminderMessage(context.Background(), id)
		if err == nil && message.TelegramMessageID != 0 {
			return message
		}

		time.Sleep(testPollInterval)
	}

	t.Fatal("reminder message was not recorded")

	return domain.ReminderMessage{}
}

func e2eWaitTakenEdit(t *testing.T, fake *fakeapi.Server) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		for _, call := range fake.CallsTo(methodEditMessageText) {
			text, _ := call.Body[fieldText].(string)
			for line := range strings.SplitSeq(text, "\n") {
				if strings.HasPrefix(line, "✅") {
					return
				}
			}
		}

		time.Sleep(testPollInterval)
	}

	t.Fatal("reminder message was not edited to a taken state")
}
