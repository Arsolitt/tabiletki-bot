package bot

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mymmrac/telego"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/tz"
)

func TestOnboardingByButton(t *testing.T) {
	tb := newTestBot(t)
	chat := int64(1002)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	tb.nowFn = func() time.Time { return now }

	tb.NewUser(chat)
	tb.Do(tb.Say(chat, "привет"))

	if state := dialogOf(t, tb, chat); state != domain.DialogOnboardTZ {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogOnboardTZ)
	}

	zones := lastSent(t, tb)
	if zones.Text != messages.CoreRU().OnboardIntro {
		t.Fatalf("onboarding intro = %q, want %q", zones.Text, messages.CoreRU().OnboardIntro)
	}

	if !strings.Contains(zones.Text, "часовой пояс") {
		t.Fatalf("onboarding intro = %q, want a mention of the time zone", zones.Text)
	}

	popular := tz.Popular()
	if len(zones.Inline) != len(popular)+1 {
		t.Fatalf("zone keyboard rows = %d, want %d", len(zones.Inline), len(popular)+1)
	}

	for index, entry := range popular {
		want, err := tz.Label(entry, now)
		if err != nil {
			t.Fatalf("label %s: %v", entry.ZoneID, err)
		}

		row := zones.Inline[index]
		if len(row) != 1 || row[0].Text != "📍 "+want ||
			row[0].CallbackData != messages.CBOnboardZone(entry.ZoneID) {
			t.Fatalf("zone row %d = %+v, want %q", index, row, want)
		}
	}

	other := zones.Inline[len(popular)]
	if len(other) != 1 || other[0].CallbackData != messages.CBOnboardZoneSearch() {
		t.Fatalf("last zone row = %+v, want the other-city button", other)
	}

	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardZoneSearch()))

	if prompt := lastEdit(t, tb).Text; prompt != messages.CoreRU().ZoneSearchPrompt {
		t.Fatalf("search prompt = %q, want %q", prompt, messages.CoreRU().ZoneSearchPrompt)
	}

	tb.Do(tb.Say(chat, "Екатеринбург"))

	results := lastSent(t, tb)
	found, ok := findButton(results.Inline, messages.CBOnboardZone("Asia/Yekaterinburg"))
	if !ok {
		t.Fatalf("search results %+v do not offer Yekaterinburg", results.Inline)
	}

	if want := "📍 Екатеринбург (UTC +5)"; found.Text != want {
		t.Fatalf("search result text = %q, want %q", found.Text, want)
	}

	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardZone("Asia/Yekaterinburg")))

	entry, ok := tz.ByZoneID("Asia/Yekaterinburg")
	if !ok {
		t.Fatal("Asia/Yekaterinburg is missing from the zone table")
	}

	confirm := lastEdit(t, tb).Text
	if !strings.HasPrefix(confirm, entry.CityRU+" — сейчас ") || !strings.HasSuffix(confirm, "Верно?") {
		t.Fatalf("zone confirmation = %q", confirm)
	}

	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardZoneConfirm("Asia/Yekaterinburg")))

	if prompt := lastSent(t, tb); prompt.Text != messages.CoreRU().LeadPrompt || len(prompt.Inline) != 2 {
		t.Fatalf("lead prompt = %+v", prompt)
	}

	tb.Do(tb.Press(chat, incomingMessageID, messages.CBOnboardLead(30)))

	done := lastSent(t, tb)
	if done.Text != messages.CoreRU().OnboardDone || len(done.Reply) == 0 {
		t.Fatalf("onboarding finish = %+v", done)
	}

	user := userOf(t, tb, chat)
	if user.Timezone != "Asia/Yekaterinburg" || user.DefaultLeadMinutes != 30 {
		t.Fatalf("stored settings = %q/%d", user.Timezone, user.DefaultLeadMinutes)
	}

	if state := dialogOf(t, tb, chat); state != domain.DialogIdle {
		t.Fatalf("dialog state after onboarding = %q, want idle", state)
	}

	if triggers := tb.Triggers(); triggers != 1 {
		t.Fatalf("triggers = %d, want 1", triggers)
	}
}

func TestOnboardingByText(t *testing.T) {
	tb := newTestBot(t)
	chat := int64(1002)

	tb.NewUser(chat)
	onboardToLead(t, tb, chat)
	tb.Do(tb.Say(chat, "1ч"))

	user := userOf(t, tb, chat)
	if user.DefaultLeadMinutes != 60 {
		t.Fatalf("lead = %d, want 60", user.DefaultLeadMinutes)
	}

	if state := dialogOf(t, tb, chat); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestOnboardingBadLeadKeepsState(t *testing.T) {
	tb := newTestBot(t)
	chat := int64(1002)

	tb.NewUser(chat)
	onboardToLead(t, tb, chat)
	tb.Do(tb.Say(chat, "когда-нибудь"))

	if text := lastSent(t, tb).Text; text != messages.CoreRU().LeadBad {
		t.Fatalf("bad lead answer = %q, want %q", text, messages.CoreRU().LeadBad)
	}

	if state := dialogOf(t, tb, chat); state != domain.DialogOnboardLead {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogOnboardLead)
	}

	if triggers := tb.Triggers(); triggers != 0 {
		t.Fatalf("triggers = %d, want 0", triggers)
	}
}

func TestStartHelpPrivacy(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/start"))
	greeting := lastSent(t, tb)
	if greeting.Text != messages.CoreRU().Greeting || len(greeting.Reply) != len(messages.MenuKeyboard()) {
		t.Fatalf("start answer = %+v", greeting)
	}

	tb.Do(tb.Cmd(tb.ChatID, "/help"))
	help := lastSent(t, tb)
	lines := strings.Split(help.Text, "\n")
	if len(lines) != len(messages.Commands()) {
		t.Fatalf("help lines = %d, want %d", len(lines), len(messages.Commands()))
	}

	for _, line := range lines {
		if !strings.HasPrefix(line, "/") || !strings.Contains(line, " — ") {
			t.Fatalf("help line %q is not a command line", line)
		}
	}

	tb.Do(tb.Cmd(tb.ChatID, "/privacy"))
	privacy := lastSent(t, tb)
	paragraphs := strings.Split(privacy.Text, "\n\n")
	if len(paragraphs) != 4 {
		t.Fatalf("privacy paragraphs = %d, want 4", len(paragraphs))
	}

	if !strings.Contains(paragraphs[3], "/reset") {
		t.Fatalf("last privacy paragraph %q does not mention /reset", paragraphs[3])
	}
}

func TestMenuLabelsRunTheirCommands(t *testing.T) {
	var called []string

	extra := Routes{Commands: map[string]MessageFunc{
		"new": func(_ context.Context, _ telego.Message) error {
			called = append(called, "new")

			return nil
		},
		"list": func(_ context.Context, _ telego.Message) error {
			called = append(called, "list")

			return nil
		},
	}}
	tb := newTestBot(t, extra)

	tb.Do(tb.Say(tb.ChatID, messages.MenuAddMed))
	tb.Do(tb.Say(tb.ChatID, messages.MenuMyMeds))

	if strings.Join(called, ",") != "new,list" {
		t.Fatalf("commands called = %v", called)
	}

	tb.Do(tb.Say(tb.ChatID, messages.MenuHistory))
	if text := lastSent(t, tb).Text; text != messages.CoreRU().HistoryEmpty {
		t.Fatalf("history label answer = %q", text)
	}

	tb.Do(tb.Say(tb.ChatID, messages.MenuSettings))
	if text := lastSent(t, tb).Text; !strings.Contains(text, messages.CoreRU().SettingsTitle) {
		t.Fatalf("settings label answer = %q", text)
	}
}

func TestUnknownCommandAndText(t *testing.T) {
	tb := newTestBot(t)

	tb.Do(tb.Cmd(tb.ChatID, "/unknown"))
	if text := lastSent(t, tb).Text; text != messages.CoreRU().UnknownCommand {
		t.Fatalf("unknown command answer = %q", text)
	}

	tb.Do(tb.Say(tb.ChatID, "что-то"))
	answer := lastSent(t, tb)
	if answer.Text != messages.CoreRU().UnknownText || len(answer.Reply) == 0 {
		t.Fatalf("unknown text answer = %+v", answer)
	}
}

func TestHandlerServesUpdates(t *testing.T) {
	tb := newTestBot(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	updates, err := tb.bot.UpdatesViaLongPolling(ctx, nil)
	if err != nil {
		t.Fatalf("start long polling: %v", err)
	}

	handler, err := tb.Handler(updates)
	if err != nil {
		t.Fatalf("build handler: %v", err)
	}

	finished := make(chan error, 1)
	go func() { finished <- handler.Start() }()

	tb.Fake.PushUpdate(tb.Cmd(tb.ChatID, "/start"))
	waitFor(t, func() bool { return len(tb.Sent()) > 0 })

	cancel()

	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("handler start: %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("handler did not stop after the context was cancelled")
	}
}

func TestNoCyrillicLiteralsOutsideMessages(t *testing.T) {
	dirs := []string{".", "../scheduler", "../sender", "../../cmd/tabiletki_bot"}

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}

		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}

			checkLatinLiterals(t, filepath.Join(dir, name))
		}
	}
}

func checkLatinLiterals(t *testing.T, path string) {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}

	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || (literal.Kind != token.STRING && literal.Kind != token.CHAR) {
			return true
		}

		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatalf("unquote %s in %s: %v", literal.Value, path, err)
		}

		for _, char := range value {
			if char > 127 {
				t.Errorf("%s:%d has a non-ASCII literal %q", path, literal.Pos(), literal.Value)

				break
			}
		}

		return true
	})
}

func onboardToLead(t *testing.T, tb *testBot, chatID int64) {
	t.Helper()

	tb.Do(tb.Say(chatID, "привет"))
	tb.Do(tb.Press(chatID, incomingMessageID, messages.CBOnboardZone(fixtureZone)))
	tb.Do(tb.Press(chatID, incomingMessageID, messages.CBOnboardZoneConfirm(fixtureZone)))

	if state := dialogOf(t, tb, chatID); state != domain.DialogOnboardLead {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogOnboardLead)
	}
}

func dialogOf(t *testing.T, tb *testBot, chatID int64) domain.DialogState {
	t.Helper()

	dialog, err := tb.Store.GetDialog(context.Background(), chatID)
	if err != nil {
		t.Fatalf("load dialog of %d: %v", chatID, err)
	}

	return dialog.State
}

func userOf(t *testing.T, tb *testBot, chatID int64) domain.User {
	t.Helper()

	user, err := tb.Store.GetUser(context.Background(), chatID)
	if err != nil {
		t.Fatalf("load user %d: %v", chatID, err)
	}

	return user
}

func lastSent(t *testing.T, tb *testBot) SentMessage {
	t.Helper()

	sent := tb.Sent()
	if len(sent) == 0 {
		t.Fatal("no message was sent")
	}

	return sent[len(sent)-1]
}

func lastEdit(t *testing.T, tb *testBot) Edit {
	t.Helper()

	edits := tb.Edits()
	if len(edits) == 0 {
		t.Fatal("no message was edited")
	}

	return edits[len(edits)-1]
}

func hasButton(rows [][]domain.Button, data string) bool {
	for _, row := range rows {
		for _, button := range row {
			if button.CallbackData == data {
				return true
			}
		}
	}

	return false
}

func findButton(rows [][]domain.Button, data string) (domain.Button, bool) {
	for _, row := range rows {
		for _, button := range row {
			if button.CallbackData == data {
				return button, true
			}
		}
	}

	return domain.Button{}, false
}

func waitFor(t *testing.T, check func() bool) {
	t.Helper()

	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}

		time.Sleep(pollInterval)
	}

	t.Fatal("condition was not met before the deadline")
}
