package scheduler

import (
	"context"
	"database/sql"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
	"github.com/Arsolitt/tabiletki_bot/internal/testutil/fakeapi"
)

const (
	testChatID       int64 = 5001
	moscowZone             = "Europe/Moscow"
	otherZone              = "Asia/Yekaterinburg"
	baseYear               = 2026
	historyDay             = 10
	baseMonth              = time.December
	pollStep               = 5 * time.Millisecond
	runDeadline            = 3 * time.Second
	splitMedications       = 7
	fullMessageItems       = 6
	fullMessageRows        = 8
	singleItemRows         = 2
)

type testClock struct {
	now time.Time
	mu  sync.Mutex
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *testClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = at
}

type fixture struct {
	store  *storage.Store
	server *fakeapi.Server
	clock  *testClock
	sched  *Scheduler
	path   string
}

type medicationSpec struct {
	name   string
	start  *domain.LocalDate
	end    *domain.LocalDate
	clocks []domain.LocalTime
	leads  []int
}

func newFixture(t *testing.T, start time.Time, opts Options) *fixture {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "scheduler.db")
	store, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	server := fakeapi.New(t)
	clock := &testClock{now: start}
	opts.Clock = clock.Now
	logger := slog.New(slog.DiscardHandler)
	snd := sender.New(server.Bot(t), sender.Options{
		PerChatInterval: time.Nanosecond,
		GlobalInterval:  time.Nanosecond,
		OnBlocked: func(ctx context.Context, chatID int64) {
			if err := store.SetUserDeliveryStatus(ctx, chatID, domain.DeliveryBlocked,
				clock.Now()); err != nil {
				t.Errorf("mark user blocked: %v", err)
			}
		},
	}, logger)

	return &fixture{
		store:  store,
		server: server,
		clock:  clock,
		sched:  New(store, snd, opts, logger),
		path:   path,
	}
}

func (f *fixture) runOnce(t *testing.T, at time.Time) {
	t.Helper()
	f.clock.Set(at)
	if err := f.sched.RunOnce(context.Background()); err != nil {
		t.Fatalf("run tick at %s: %v", at, err)
	}
}

func (f *fixture) runFull(t *testing.T, at time.Time) {
	t.Helper()
	f.clock.Set(at)
	if err := f.sched.RunFull(context.Background()); err != nil {
		t.Fatalf("run catch-up tick at %s: %v", at, err)
	}
}

func (f *fixture) saveLastTick(t *testing.T, at time.Time) {
	t.Helper()
	if err := f.store.SaveLastTick(context.Background(), at); err != nil {
		t.Fatalf("save last tick: %v", err)
	}
}

func (f *fixture) addUser(t *testing.T, zone string) {
	t.Helper()
	ctx := context.Background()
	now := f.clock.Now()
	if _, err := f.store.TouchUser(ctx, testChatID, now); err != nil {
		t.Fatalf("touch user: %v", err)
	}
	if err := f.store.UpdateUserSettings(ctx, testChatID, zone, domain.DefaultLeadMinutes, now); err != nil {
		t.Fatalf("update user settings: %v", err)
	}
}

func (f *fixture) addMedication(t *testing.T, spec medicationSpec) int64 {
	t.Helper()
	times := make([]domain.MedicationTime, 0, len(spec.clocks))
	for position, clock := range spec.clocks {
		times = append(times, domain.MedicationTime{Position: position, Clock: clock})
	}
	created, err := f.store.CreateMedication(context.Background(), domain.Medication{
		ChatID:      testChatID,
		Name:        spec.name,
		DayPattern:  domain.DayPatternEveryDay,
		Times:       times,
		StartDate:   spec.start,
		EndDate:     spec.end,
		CustomLeads: spec.leads,
	}, f.clock.Now())
	if err != nil {
		t.Fatalf("create medication %q: %v", spec.name, err)
	}

	return created.ID
}

func (f *fixture) intakeOf(t *testing.T, medID int64) domain.Intake {
	t.Helper()
	in, err := f.store.EnsureIntake(context.Background(), domain.Intake{
		ChatID:       testChatID,
		MedicationID: medID,
		LocalDate:    localDate(),
		Clock:        morning(),
		Status:       domain.IntakePending,
	})
	if err != nil {
		t.Fatalf("load intake of medication %d: %v", medID, err)
	}

	return in
}

func (f *fixture) countRows(t *testing.T, query string) int {
	t.Helper()
	db := f.openDB(t)
	defer func() { _ = db.Close() }()

	var count int
	if err := db.QueryRowContext(context.Background(), query).Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}

	return count
}

func (f *fixture) reminderStatuses(t *testing.T, intakeID int64) []string {
	t.Helper()
	db := f.openDB(t)
	defer func() { _ = db.Close() }()

	rows, err := db.QueryContext(context.Background(),
		"SELECT status FROM reminders WHERE intake_id = ? ORDER BY fire_at", intakeID)
	if err != nil {
		t.Fatalf("query reminder statuses: %v", err)
	}
	defer func() { _ = rows.Close() }()

	var statuses []string
	for rows.Next() {
		var status string
		if err := rows.Scan(&status); err != nil {
			t.Fatalf("scan reminder status: %v", err)
		}
		statuses = append(statuses, status)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read reminder statuses: %v", err)
	}

	return statuses
}

func (f *fixture) openDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", f.path+"?_busy_timeout=5000")
	if err != nil {
		t.Fatalf("open raw database: %v", err)
	}

	return db
}

func utc(day, hour, minute int) time.Time {
	return time.Date(baseYear, baseMonth, day, hour, minute, 0, 0, time.UTC)
}

func localDate() domain.LocalDate {
	return domain.LocalDate{Year: baseYear, Month: baseMonth, Day: historyDay}
}

func morning() domain.LocalTime {
	return domain.LocalTime{Hour: 9, Minute: 0}
}

func sendCalls(server *fakeapi.Server) []fakeapi.Call {
	return server.CallsTo("sendMessage")
}

func sentTexts(server *fakeapi.Server) []string {
	calls := sendCalls(server)
	texts := make([]string, 0, len(calls))
	for _, call := range calls {
		text, _ := call.Body["text"].(string)
		texts = append(texts, text)
	}

	return texts
}

func inlineKeyboard(t *testing.T, call fakeapi.Call) []any {
	t.Helper()
	markup, ok := call.Body["reply_markup"].(map[string]any)
	if !ok {
		t.Fatalf("reply markup: got %T", call.Body["reply_markup"])
	}
	rows, ok := markup["inline_keyboard"].([]any)
	if !ok {
		t.Fatalf("inline keyboard: got %T", markup["inline_keyboard"])
	}

	return rows
}

func keyboardRows(t *testing.T, call fakeapi.Call) int {
	t.Helper()

	return len(inlineKeyboard(t, call))
}

func buttonTexts(t *testing.T, call fakeapi.Call) []string {
	t.Helper()
	rows := inlineKeyboard(t, call)
	texts := make([]string, 0, len(rows))
	for _, rawRow := range rows {
		row, ok := rawRow.([]any)
		if !ok {
			t.Fatalf("keyboard row: got %T", rawRow)
		}
		for _, rawButton := range row {
			button, ok := rawButton.(map[string]any)
			if !ok {
				t.Fatalf("keyboard button: got %T", rawButton)
			}
			text, ok := button["text"].(string)
			if !ok {
				t.Fatalf("keyboard button text: got %T", button["text"])
			}
			texts = append(texts, text)
		}
	}

	return texts
}

func waitUntil(t *testing.T, limit time.Duration, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(pollStep)
	}
	t.Fatal("condition was not met before the deadline")
}

func requireEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func requireTexts(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func assertSends(t *testing.T, server *fakeapi.Server, want int) {
	t.Helper()
	requireEqual(t, len(sendCalls(server)), want)
}

func TestFinalReminderRepeatsAndMissed(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	medID := f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 5, 44))
	assertSends(t, f.server, 0)

	f.runOnce(t, utc(historyDay, 5, 45))
	texts := sentTexts(f.server)
	requireEqual(t, len(texts), 1)
	requireEqual(t, texts[0], "💊 Приём в 09:00 (через 15 минут)\n• Аторвастатин")
	requireEqual(t, keyboardRows(t, sendCalls(f.server)[0]), singleItemRows)

	f.runOnce(t, utc(historyDay, 6, 0))
	f.runOnce(t, utc(historyDay, 6, 15))
	f.runOnce(t, utc(historyDay, 6, 30))
	texts = sentTexts(f.server)
	requireEqual(t, len(texts), 4)
	for _, text := range texts[1:] {
		requireEqual(t, text, "⏰ Пора принимать (09:00)\n• Аторвастатин")
	}

	f.runOnce(t, utc(historyDay, 6, 45))
	assertSends(t, f.server, 4)
	requireEqual(t, f.intakeOf(t, medID).Status, domain.IntakeMissed)
}

func TestLeadZeroGivesSingleMessage(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 59), Options{})
	f.addUser(t, moscowZone)
	medID := f.addMedication(t, medicationSpec{
		name:   "Метформин",
		clocks: []domain.LocalTime{morning()},
		leads:  []int{0},
	})

	f.runOnce(t, utc(historyDay, 5, 59))
	assertSends(t, f.server, 0)

	f.runOnce(t, utc(historyDay, 6, 0))
	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0], "💊 Приём в 09:00\n• Метформин")

	f.runOnce(t, utc(historyDay, 6, 15))
	f.runOnce(t, utc(historyDay, 6, 30))
	f.runOnce(t, utc(historyDay, 6, 45))
	assertSends(t, f.server, 4)
	requireEqual(t, f.intakeOf(t, medID).Status, domain.IntakeNotified)

	f.runOnce(t, utc(historyDay, 7, 0))
	assertSends(t, f.server, 4)
	requireEqual(t, f.intakeOf(t, medID).Status, domain.IntakeMissed)
}

func TestLargeGroupIsSplitAcrossMessages(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	for index := range splitMedications {
		f.addMedication(t, medicationSpec{
			name:   "Лекарство " + string(rune('1'+index)),
			clocks: []domain.LocalTime{morning()},
		})
	}

	f.runOnce(t, utc(historyDay, 5, 45))
	calls := sendCalls(f.server)
	requireEqual(t, len(calls), 2)

	texts := sentTexts(f.server)
	requireEqual(t, strings.Count(texts[0], "\n• "), fullMessageItems)
	requireEqual(t, strings.Count(texts[1], "\n• "), 1)
	requireEqual(t, keyboardRows(t, calls[0]), fullMessageRows)
}

func TestCustomLeadsProduceEarlyReminders(t *testing.T) {
	f := newFixture(t, utc(historyDay-1, 5, 44), Options{})
	f.addUser(t, moscowZone)
	start := localDate()
	f.addMedication(t, medicationSpec{name: "Альфа", clocks: []domain.LocalTime{morning()}})
	f.addMedication(t, medicationSpec{name: "Бета", clocks: []domain.LocalTime{morning()}})
	f.addMedication(t, medicationSpec{
		name:   "Гамма",
		start:  &start,
		clocks: []domain.LocalTime{morning()},
		leads:  []int{1440, 60, 15},
	})

	f.saveLastTick(t, utc(historyDay-1, 6, 0))
	f.runOnce(t, utc(historyDay-1, 6, 0))
	texts := sentTexts(f.server)
	requireEqual(t, len(texts), 1)
	requireEqual(t, texts[0], "💊 Через сутки, в 09:00\n• Гамма")
	requireTexts(t, buttonTexts(t, sendCalls(f.server)[0]), []string{"✅ Гамма", "⏭\uFE0F Пропустить"})

	f.runOnce(t, utc(historyDay, 5, 0))
	texts = sentTexts(f.server)
	requireEqual(t, len(texts), 2)
	requireEqual(t, texts[1], "💊 Через 1 час, в 09:00\n• Гамма")
	requireTexts(t, buttonTexts(t, sendCalls(f.server)[1]), []string{"✅ Гамма", "⏭\uFE0F Пропустить"})

	f.runOnce(t, utc(historyDay, 5, 45))
	texts = sentTexts(f.server)
	requireEqual(t, len(texts), 3)
	requireEqual(t, texts[2], "💊 Приём в 09:00 (через 15 минут)\n• Альфа\n• Бета\n• Гамма")
}

func TestClosedIntakeIsNotListedInRepeat(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	takenID := f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	f.addMedication(t, medicationSpec{name: "Метформин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 5, 45))
	assertSends(t, f.server, 1)

	intake := f.intakeOf(t, takenID)
	if _, err := f.store.CloseIntake(context.Background(), testChatID, intake.ID,
		domain.IntakeTaken, utc(historyDay, 5, 50)); err != nil {
		t.Fatalf("close intake as taken: %v", err)
	}

	f.runOnce(t, utc(historyDay, 6, 0))
	texts := sentTexts(f.server)
	requireEqual(t, len(texts), 2)
	requireEqual(t, texts[1], "⏰ Пора принимать (09:00)\n• Метформин")
}

func TestOverdueReminderIsDeliveredAfterGap(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	medID := f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 5, 44))
	assertSends(t, f.server, 0)

	f.runOnce(t, utc(historyDay, 7, 20))
	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0],
		"⏳ Просрочено на 1 ч 20 мин, приём был в 09:00\n• Аторвастатин")

	f.runOnce(t, utc(historyDay, 7, 35))
	requireEqual(t, f.intakeOf(t, medID).Status, domain.IntakeMissed)

	stale := newFixture(t, utc(historyDay, 5, 44), Options{})
	stale.addUser(t, moscowZone)
	stale.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	stale.runOnce(t, utc(historyDay, 5, 44))
	stale.runOnce(t, utc(historyDay, 18, 45))
	assertSends(t, stale.server, 0)
}

func TestTickAfterGapDeliversOverdueReminder(t *testing.T) {
	f := newFixture(t, utc(historyDay, 8, 0), Options{})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	f.saveLastTick(t, utc(historyDay, 5, 0))

	f.runOnce(t, utc(historyDay, 8, 0))
	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0],
		"⏳ Просрочено на 2 часа, приём был в 09:00\n• Аторвастатин")
}

func TestCatchUpMaterializesNewSchedule(t *testing.T) {
	fresh := newFixture(t, utc(historyDay, 5, 50), Options{})
	fresh.addUser(t, moscowZone)
	fresh.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	fresh.saveLastTick(t, utc(historyDay, 5, 50).Add(-time.Minute))

	fresh.runFull(t, utc(historyDay, 5, 50))
	assertSends(t, fresh.server, 1)
	requireEqual(t, sentTexts(fresh.server)[0], "💊 Приём в 09:00 (через 10 минут)\n• Аторвастатин")

	late := newFixture(t, utc(historyDay, 6, 10), Options{})
	late.addUser(t, moscowZone)
	late.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	late.saveLastTick(t, utc(historyDay, 6, 10).Add(-time.Minute))

	late.runFull(t, utc(historyDay, 6, 10))
	assertSends(t, late.server, 0)
}

func TestMissedTransitionRunsBeforeDelivery(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	medID := f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 5, 44))
	f.runOnce(t, utc(historyDay, 5, 45))
	assertSends(t, f.server, 1)

	f.runOnce(t, utc(historyDay, 7, 0))

	assertSends(t, f.server, 1)

	intake := f.intakeOf(t, medID)
	requireEqual(t, intake.Status, domain.IntakeMissed)
	requireTexts(t, f.reminderStatuses(t, intake.ID), []string{
		string(domain.ReminderSent),
		string(domain.ReminderCancelled),
		string(domain.ReminderCancelled),
		string(domain.ReminderCancelled),
	})
}

func TestBlockedUserGetsNoNewSchedule(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	f.server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Forbidden: bot was blocked by the user",
		Code:        403,
	})

	f.runOnce(t, utc(historyDay, 5, 45))
	f.runFull(t, utc(historyDay, 6, 10))

	requireEqual(t, f.countRows(t, "SELECT COUNT(*) FROM intakes"), 0)
	requireEqual(t, f.countRows(t, "SELECT COUNT(*) FROM reminders"), 0)
}

func TestLateDeliverySkipsElapsedRepeats(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 5, 44))

	f.runOnce(t, utc(historyDay, 6, 20))
	texts := sentTexts(f.server)
	requireEqual(t, len(texts), 1)
	requireEqual(t, texts[0], "⏳ Просрочено на 20 минут, приём был в 09:00\n• Аторвастатин")

	f.runOnce(t, utc(historyDay, 6, 25))
	assertSends(t, f.server, 1)

	f.runOnce(t, utc(historyDay, 6, 30))
	texts = sentTexts(f.server)
	requireEqual(t, len(texts), 2)
	requireEqual(t, texts[1], "⏰ Пора принимать (09:00)\n• Аторвастатин")
}

func TestBlockedChatSkipsItsRemainingChunks(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Альфа", clocks: []domain.LocalTime{morning()}})
	f.addMedication(t, medicationSpec{
		name:   "Бета",
		clocks: []domain.LocalTime{{Hour: 9, Minute: 15}},
		leads:  []int{30},
	})
	f.server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Forbidden: bot was blocked by the user",
		Code:        403,
	})

	f.runOnce(t, utc(historyDay, 5, 44))
	f.runOnce(t, utc(historyDay, 5, 45))

	assertSends(t, f.server, 1)
}

func TestBlockedUserCollectionStopsAndResumes(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	medID := f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	f.server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Forbidden: bot was blocked by the user",
		Code:        403,
	})

	f.runOnce(t, utc(historyDay, 5, 45))

	user, err := f.store.GetUser(context.Background(), testChatID)
	if err != nil {
		t.Fatalf("load user: %v", err)
	}
	requireEqual(t, user.DeliveryStatus, domain.DeliveryBlocked)

	open, err := f.store.HasOpenOrFutureIntakes(context.Background(), medID, utc(historyDay, 5, 45))
	if err != nil {
		t.Fatalf("check future intakes: %v", err)
	}
	requireEqual(t, open, false)

	pruned, err := f.store.PruneUnsentReminderMessages(context.Background(), utc(historyDay, 23, 0))
	if err != nil {
		t.Fatalf("prune unsent messages: %v", err)
	}
	requireEqual(t, pruned, int64(0))

	f.server.Reset()
	f.runOnce(t, utc(historyDay, 5, 46))
	assertSends(t, f.server, 0)

	if err := f.store.SetUserDeliveryStatus(context.Background(), testChatID, domain.DeliveryOK,
		utc(historyDay, 5, 46)); err != nil {
		t.Fatalf("mark user reachable: %v", err)
	}

	f.runFull(t, utc(historyDay, 5, 46))
	assertSends(t, f.server, 1)
}

func TestLastIntakeOfCourseFinishesMedication(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	end := localDate()
	medID := f.addMedication(t, medicationSpec{
		name:   "Аторвастатин",
		end:    &end,
		clocks: []domain.LocalTime{morning()},
	})

	f.runOnce(t, utc(historyDay, 5, 45))
	texts := sentTexts(f.server)
	requireEqual(t, len(texts), 1)
	if !strings.HasSuffix(texts[0], "Это последний приём курса.") {
		t.Fatalf("final message = %q", texts[0])
	}

	f.runOnce(t, utc(historyDay, 21, 30))
	stored, err := f.store.GetMedication(context.Background(), testChatID, medID)
	if err != nil {
		t.Fatalf("load medication: %v", err)
	}
	requireEqual(t, stored.Status, domain.MedStatusFinished)
}

func TestFailedSendIsRetriedOnNextTick(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})
	f.server.FailNext(fakeapi.ScriptedError{
		Method:      "sendMessage",
		Description: "Internal Server Error",
		Code:        500,
	})

	f.runOnce(t, utc(historyDay, 5, 45))
	pruned, err := f.store.PruneUnsentReminderMessages(context.Background(), utc(historyDay, 23, 0))
	if err != nil {
		t.Fatalf("prune unsent messages: %v", err)
	}
	requireEqual(t, pruned, int64(0))

	f.server.Reset()
	f.runOnce(t, utc(historyDay, 5, 46))
	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0], "💊 Приём в 09:00 (через 14 минут)\n• Аторвастатин")
}

func TestFailedTickKeepsLastTickAndReplaysWindow(t *testing.T) {
	ctx := context.Background()
	first := utc(historyDay, 5, 44)
	second := utc(historyDay, 5, 50)
	f := newFixture(t, first, Options{})
	f.addUser(t, moscowZone)

	f.runOnce(t, first)

	// The medication is added after the first tick so its reminder can only be
	// scheduled by a tick whose window still starts at the first tick.
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.clock.Set(second)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.sched.RunOnce(canceled); err == nil {
		t.Fatal("canceled tick returned no error")
	}

	stored, err := f.store.LastTickAt(ctx)
	if err != nil {
		t.Fatalf("load last tick after failed tick: %v", err)
	}
	if !stored.Equal(first) {
		t.Fatalf("last tick after failed tick: got %s, want %s", stored, first)
	}

	f.runOnce(t, second)

	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0], "💊 Приём в 09:00 (через 10 минут)\n• Аторвастатин")

	stored, err = f.store.LastTickAt(ctx)
	if err != nil {
		t.Fatalf("load last tick after replay: %v", err)
	}
	if !stored.Equal(second) {
		t.Fatalf("last tick after replay: got %s, want %s", stored, second)
	}
}

func TestTriggerRunsCatchUpTick(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{TickInterval: time.Hour})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	defer cancel()

	go func() { done <- f.sched.Run(ctx) }()

	waitUntil(t, runDeadline, func() bool {
		return f.sched.LastTickAt().Equal(utc(historyDay, 5, 44))
	})
	assertSends(t, f.server, 0)

	f.clock.Set(utc(historyDay, 6, 0))
	f.sched.Trigger()
	waitUntil(t, runDeadline, func() bool {
		return f.sched.LastTickAt().Equal(utc(historyDay, 6, 0))
	})
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0], "💊 Приём в 09:00\n• Аторвастатин")
}

func TestReminderFollowsUserZone(t *testing.T) {
	f := newFixture(t, utc(historyDay, 3, 44), Options{})
	f.addUser(t, otherZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 3, 44))
	assertSends(t, f.server, 0)

	f.runOnce(t, utc(historyDay, 3, 45))
	assertSends(t, f.server, 1)
	requireEqual(t, sentTexts(f.server)[0], "💊 Приём в 09:00 (через 15 минут)\n• Аторвастатин")
}

func TestRemindersArePlainTextWithSound(t *testing.T) {
	f := newFixture(t, utc(historyDay, 5, 44), Options{})
	f.addUser(t, moscowZone)
	f.addMedication(t, medicationSpec{name: "Аторвастатин", clocks: []domain.LocalTime{morning()}})

	f.runOnce(t, utc(historyDay, 5, 45))
	f.runOnce(t, utc(historyDay, 6, 0))

	calls := sendCalls(f.server)
	requireEqual(t, len(calls), 2)
	for _, call := range calls {
		if _, ok := call.Body["disable_notification"]; ok {
			t.Errorf("message carries disable_notification: %v", call.Body["disable_notification"])
		}
		if _, ok := call.Body["parse_mode"]; ok {
			t.Errorf("message carries parse_mode: %v", call.Body["parse_mode"])
		}
	}
}
