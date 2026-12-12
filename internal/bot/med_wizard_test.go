package bot

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
)

const (
	mwChatOther           int64 = 2002
	mwMedName                   = "Аторвастатин"
	mwSecondName                = "Аспирин"
	mwNoteText                  = "после еды"
	mwMorningClock              = "09:00"
	mwEveningClock              = "21:00"
	mwMorningDose               = "1 таблетка"
	mwEveningDose               = "2 таблетки"
	mwNoonClock                 = "18:30"
	mwEndDateText               = "31.03.2027"
	mwStartDateText             = "01.03.2027"
	mwBadDateText               = "31.02.2027"
	mwLongNameRunes             = 65
	mwLongNoteRunes             = 129
	mwLongDoseRunes             = 33
	mwTimesInDay                = 12
	mwTimeLimit                 = domain.MaxIntakeTimesPerMed
	mwMedLimit                  = domain.MaxMedicationsPerUser
	mwMoscowOffsetSeconds       = 3 * 60 * 60
	mwLeadHour                  = 60
	mwLeadQuarter               = 15
	mwResumeMessageID           = 42
)

type mwRejection struct {
	setup func(t *testing.T, tb *testBot)
	send  func(t *testing.T, tb *testBot)
	name  string
	want  string
	state domain.DialogState
}

func mwNewBot(t *testing.T) *testBot {
	t.Helper()

	tb := newTestBot(t)
	tb.Mount(tb.MedRoutes())

	return tb
}

func mwSend(t *testing.T, tb *testBot, text string) {
	t.Helper()

	tb.Do(tb.Say(tb.ChatID, text))
}

func mwTap(t *testing.T, tb *testBot, data string) {
	t.Helper()

	tb.Do(tb.Press(tb.ChatID, incomingMessageID, data))
}

func mwTapAt(t *testing.T, tb *testBot, messageID int, data string) {
	t.Helper()

	tb.Do(tb.Press(tb.ChatID, messageID, data))
}

func mwLastSent(t *testing.T, tb *testBot) SentMessage {
	t.Helper()

	sent := tb.Sent()
	if len(sent) == 0 {
		t.Fatal("no sent messages")
	}

	return sent[len(sent)-1]
}

func mwLastEdit(t *testing.T, tb *testBot) Edit {
	t.Helper()

	edits := tb.Edits()
	if len(edits) == 0 {
		t.Fatal("no edited messages")
	}

	return edits[len(edits)-1]
}

func mwLastToast(t *testing.T, tb *testBot) string {
	t.Helper()

	toasts := tb.Toasts()
	if len(toasts) == 0 {
		t.Fatal("no toasts")
	}

	return toasts[len(toasts)-1]
}

func mwDialogState(t *testing.T, tb *testBot) domain.DialogState {
	t.Helper()

	dialog, err := tb.Store.GetDialog(context.Background(), tb.ChatID)
	if err != nil {
		t.Fatalf("load dialog: %v", err)
	}

	return dialog.State
}

func mwHasButton(rows [][]domain.Button, data string) bool {
	for _, row := range rows {
		for _, button := range row {
			if button.CallbackData == data {
				return true
			}
		}
	}

	return false
}

func mwButtonText(t *testing.T, rows [][]domain.Button, data string) string {
	t.Helper()

	for _, row := range rows {
		for _, button := range row {
			if button.CallbackData == data {
				return button.Text
			}
		}
	}

	t.Fatalf("button %q not found", data)

	return ""
}

func mwClock(t *testing.T, value string) domain.LocalTime {
	t.Helper()

	clock, err := domain.ParseClock(value)
	if err != nil {
		t.Fatalf("parse clock %q: %v", value, err)
	}

	return clock
}

func mwDate(t *testing.T, value string) domain.LocalDate {
	t.Helper()

	date, err := domain.ParseLocalDateRU(value)
	if err != nil {
		t.Fatalf("parse date %q: %v", value, err)
	}

	return date
}

func mwSeed(t *testing.T, tb *testBot, name string, status domain.MedicationStatus) domain.Medication {
	t.Helper()

	med := tb.SeedMed(domain.Medication{
		Name:       name,
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: mwClock(t, mwMorningClock)}},
	})

	if status == domain.MedStatusActive {
		return med
	}

	moved, err := tb.Store.TransitionMedicationStatus(
		context.Background(), tb.ChatID, med.ID, status, time.Now(),
	)
	if err != nil {
		t.Fatalf("move medication %d to %s: %v", med.ID, status, err)
	}

	return moved
}

func mwStartAdd(t *testing.T, tb *testBot) {
	t.Helper()

	tb.Do(tb.Cmd(tb.ChatID, "/new"))
}

func mwWalkTimes(t *testing.T, tb *testBot) {
	t.Helper()

	mwStartAdd(t, tb)
	mwSend(t, tb, mwMedName)
	mwTap(t, tb, messages.CBWizardSkip())
}

func mwWalkDays(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkTimes(t, tb)
	mwSend(t, tb, mwMorningClock)
	mwTap(t, tb, messages.CBWizardTimesDone())
}

func mwWalkStart(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkDays(t, tb)
	mwTap(t, tb, messages.CBWizardDaysAll())
}

func mwWalkEnd(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkStart(t, tb)
	mwTap(t, tb, messages.CBWizardSkip())
}

func mwWalkLeads(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkEnd(t, tb)
	mwSend(t, tb, mwEndDateText)
}

func mwWalkCustomLeads(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkLeads(t, tb)
	mwTap(t, tb, messages.CBWizardLeadCustom())
}

func mwWalkSummary(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkLeads(t, tb)
	mwTap(t, tb, messages.CBWizardLeadDefault())
}

func mwFinishFrom(t *testing.T, tb *testBot) {
	t.Helper()

	mwWalkEnd(t, tb)
	mwSend(t, tb, mwEndDateText)
	mwTap(t, tb, messages.CBWizardLeadDefault())
	mwTap(t, tb, messages.CBWizardSave())
}

func TestMedWizardAddCreatesMedication(t *testing.T) {
	tb := mwNewBot(t)

	mwStartAdd(t, tb)
	mwCheckNamePrompt(t, tb)
	mwSend(t, tb, mwMedName)
	mwCheckNotePrompt(t, tb)
	mwTap(t, tb, messages.CBWizardSkip())
	mwCheckTimesPrompt(t, tb)
	mwTypeTimes(t, tb)
	mwCheckTimesRows(t, tb)
	mwTap(t, tb, messages.CBWizardTimesDone())
	mwCheckDaysPrompt(t, tb)
	mwTapDay(t, tb, 0)
	mwTapDay(t, tb, 2)
	mwTap(t, tb, messages.CBWizardDaysDone())
	mwCheckEditText(t, tb, messages.WizardRU().StartPrompt)
	mwTap(t, tb, messages.CBWizardSkip())
	mwCheckEditText(t, tb, messages.WizardRU().EndPrompt)
	mwSend(t, tb, mwEndDateText)
	mwCheckLeadsPrompt(t, tb)
	mwTap(t, tb, messages.CBWizardLeadDefault())
	mwCheckSummary(t, tb)
	mwTap(t, tb, messages.CBWizardSave())
	mwCheckSavedMedication(t, tb)
}

func mwCheckNamePrompt(t *testing.T, tb *testBot) {
	t.Helper()

	sent := mwLastSent(t, tb)
	if sent.Text != messages.WizardRU().NamePrompt {
		t.Fatalf("name prompt = %q", sent.Text)
	}

	if sent.Inline != nil {
		t.Fatalf("add mode name prompt has buttons %v", sent.Inline)
	}
}

func mwCheckNotePrompt(t *testing.T, tb *testBot) {
	t.Helper()

	sent := mwLastSent(t, tb)
	if sent.Text != messages.WizardRU().NotePrompt {
		t.Fatalf("note prompt = %q", sent.Text)
	}

	if !mwHasButton(sent.Inline, messages.CBWizardSkip()) {
		t.Fatal("note prompt has no skip button")
	}

	if mwHasButton(sent.Inline, messages.CBWizardKeep()) {
		t.Fatal("add mode note prompt offers keep")
	}
}

func mwCheckTimesPrompt(t *testing.T, tb *testBot) {
	t.Helper()

	edit := mwLastEdit(t, tb)
	if edit.Text != messages.WizardRU().TimesPrompt {
		t.Fatalf("times prompt = %q", edit.Text)
	}

	if !mwHasButton(edit.Inline, messages.CBWizardTimesDone()) {
		t.Fatal("times prompt has no done button")
	}
}

func mwTypeTimes(t *testing.T, tb *testBot) {
	t.Helper()

	mwSend(t, tb, mwMorningClock+" "+mwMorningDose)
	mwSend(t, tb, mwEveningClock)
}

func mwCheckTimesRows(t *testing.T, tb *testBot) {
	t.Helper()

	texts := messages.WizardRU()
	sent := mwLastSent(t, tb)

	wantRow := texts.TimeRemoveLabel(mwClock(t, mwMorningClock), mwMorningDose)
	if got := mwButtonText(t, sent.Inline, messages.CBWizardTimeRemove(0)); got != wantRow {
		t.Fatalf("first time row = %q, want %q", got, wantRow)
	}

	if len(sent.Inline) != 3 {
		t.Fatalf("times rows = %d, want 3", len(sent.Inline))
	}
}

func mwCheckDaysPrompt(t *testing.T, tb *testBot) {
	t.Helper()

	texts := messages.WizardRU()
	edit := mwLastEdit(t, tb)

	if edit.Text != texts.DaysPrompt {
		t.Fatalf("days prompt = %q, want %q", edit.Text, texts.DaysPrompt)
	}

	for index, name := range texts.DayNames() {
		if got := mwButtonText(t, edit.Inline, messages.CBWizardDayToggle(index)); got != "⬜ "+name {
			t.Fatalf("day %d label = %q, want %q", index, got, name)
		}
	}

	if !mwHasButton(edit.Inline, messages.CBWizardDaysAll()) {
		t.Fatal("days prompt has no every-day button")
	}

	if !mwHasButton(edit.Inline, messages.CBWizardDaysDone()) {
		t.Fatal("days prompt has no done button")
	}
}

func mwTapDay(t *testing.T, tb *testBot, index int) {
	t.Helper()

	texts := messages.WizardRU()
	mwTap(t, tb, messages.CBWizardDayToggle(index))

	edit := mwLastEdit(t, tb)
	want := texts.DayLabel(texts.DayNames()[index], true)
	if got := mwButtonText(t, edit.Inline, messages.CBWizardDayToggle(index)); got != want {
		t.Fatalf("day %d label = %q, want %q", index, got, want)
	}
}

func mwCheckEditText(t *testing.T, tb *testBot, want string) {
	t.Helper()

	if edit := mwLastEdit(t, tb); edit.Text != want {
		t.Fatalf("screen = %q, want %q", edit.Text, want)
	}
}

func mwCheckLeadsPrompt(t *testing.T, tb *testBot) {
	t.Helper()

	texts := messages.WizardRU()
	sent := mwLastSent(t, tb)

	if sent.Text != texts.LeadsPrompt {
		t.Fatalf("leads prompt = %q, want %q", sent.Text, texts.LeadsPrompt)
	}

	wantLead := fmt.Sprintf(texts.LeadDefaultFmt, messages.FormatLeadRU(fixtureLead))
	if got := mwButtonText(t, sent.Inline, messages.CBWizardLeadDefault()); got != wantLead {
		t.Fatalf("default lead label = %q, want %q", got, wantLead)
	}
}

func mwCheckSummary(t *testing.T, tb *testBot) {
	t.Helper()

	want := "Проверьте:\n\n" +
		"Название: " + mwMedName + "\n" +
		"Время приёма:\n" +
		"• 09:00 — 1 таблетка\n" +
		"• 21:00\n" +
		"Дни: Пн, Ср\n" +
		"Начало: не задано\n" +
		"Окончание: 31.03.2027 (включительно)\n" +
		"Напоминать: по умолчанию (15 минут)"

	if edit := mwLastEdit(t, tb); edit.Text != want {
		t.Fatalf("summary = %q, want %q", edit.Text, want)
	}
}

func mwCheckSavedMedication(t *testing.T, tb *testBot) {
	t.Helper()

	meds, err := tb.Store.ListMedications(context.Background(), tb.ChatID, domain.MedStatusActive)
	if err != nil {
		t.Fatalf("list medications: %v", err)
	}

	if len(meds) != 1 {
		t.Fatalf("active medications = %d, want 1", len(meds))
	}

	med := meds[0]
	if med.Name != mwMedName || med.Note != "" || med.Status != domain.MedStatusActive {
		t.Fatalf("stored medication = %+v", med)
	}

	if med.DayPattern != domain.DayPatternWeekdays {
		t.Fatalf("day pattern = %q, want weekdays", med.DayPattern)
	}

	wantMask := domain.WeekdayBit(time.Monday) | domain.WeekdayBit(time.Wednesday)
	if med.WeekdayMask != wantMask {
		t.Fatalf("weekday mask = %d, want %d", med.WeekdayMask, wantMask)
	}

	if med.StartDate != nil {
		t.Fatalf("start date = %v, want nil", med.StartDate)
	}

	if med.EndDate == nil || *med.EndDate != mwDate(t, mwEndDateText) {
		t.Fatalf("end date = %v, want %s", med.EndDate, mwEndDateText)
	}

	if len(med.Times) != 2 {
		t.Fatalf("times = %d, want 2", len(med.Times))
	}

	if med.Times[0].Clock != mwClock(t, mwMorningClock) || med.Times[0].Dose != mwMorningDose {
		t.Fatalf("first time = %+v", med.Times[0])
	}

	if med.Times[1].Clock != mwClock(t, mwEveningClock) || med.Times[1].Dose != "" {
		t.Fatalf("second time = %+v", med.Times[1])
	}

	sent := mwLastSent(t, tb)
	if sent.Text != messages.WizardRU().SavedNew {
		t.Fatalf("saved text = %q", sent.Text)
	}

	if sent.Reply == nil || sent.Inline != nil {
		t.Fatalf("saved keyboard = %v / %v, want menu", sent.Inline, sent.Reply)
	}

	if tb.Triggers() != 1 {
		t.Fatalf("triggers = %d, want 1", tb.Triggers())
	}

	if state := mwDialogState(t, tb); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}
}

func TestMedWizardEditKeepsStatusAndCreation(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	start := mwDate(t, mwStartDateText)
	end := mwDate(t, mwEndDateText)
	seed := tb.SeedMed(domain.Medication{
		Name:       mwMedName,
		Note:       mwNoteText,
		DayPattern: domain.DayPatternEveryDay,
		Times: []domain.MedicationTime{
			{Clock: mwClock(t, mwMorningClock), Dose: mwMorningDose},
			{Clock: mwClock(t, mwEveningClock), Dose: mwMorningDose},
		},
		CustomLeads: []int{mwLeadHour, mwLeadQuarter},
		StartDate:   &start,
		EndDate:     &end,
	})

	tb.Do(tb.Cmd(tb.ChatID, "/list"))
	mwTap(t, tb, messages.CBMedCard(seed.ID))
	mwTap(t, tb, messages.CBMedEdit(seed.ID))

	edit := mwLastEdit(t, tb)
	if edit.Text != texts.NamePrompt || !mwHasButton(edit.Inline, messages.CBWizardKeep()) {
		t.Fatalf("edit name screen = %q %v", edit.Text, edit.Inline)
	}

	mwTap(t, tb, messages.CBWizardKeep())
	edit = mwLastEdit(t, tb)
	if edit.Text != texts.NotePrompt || !mwHasButton(edit.Inline, messages.CBWizardKeep()) {
		t.Fatalf("edit note screen = %q %v", edit.Text, edit.Inline)
	}

	mwTap(t, tb, messages.CBWizardKeep())
	edit = mwLastEdit(t, tb)
	if len(edit.Inline) != 3 {
		t.Fatalf("edit times rows = %d, want 3", len(edit.Inline))
	}

	mwTap(t, tb, messages.CBWizardTimeRemove(0))
	edit = mwLastEdit(t, tb)
	wantRow := texts.TimeRemoveLabel(mwClock(t, mwEveningClock), mwMorningDose)
	if got := mwButtonText(t, edit.Inline, messages.CBWizardTimeRemove(0)); got != wantRow {
		t.Fatalf("remaining time row = %q, want %q", got, wantRow)
	}

	mwSend(t, tb, mwNoonClock+" "+mwEveningDose)
	mwTap(t, tb, messages.CBWizardTimesDone())
	mwTap(t, tb, messages.CBWizardDaysAll())

	edit = mwLastEdit(t, tb)
	if edit.Text != texts.StartPrompt || !mwHasButton(edit.Inline, messages.CBWizardKeep()) {
		t.Fatalf("edit start screen = %q %v", edit.Text, edit.Inline)
	}

	mwTap(t, tb, messages.CBWizardKeep())
	edit = mwLastEdit(t, tb)
	if edit.Text != texts.EndPrompt || !mwHasButton(edit.Inline, messages.CBWizardKeep()) {
		t.Fatalf("edit end screen = %q %v", edit.Text, edit.Inline)
	}

	mwTap(t, tb, messages.CBWizardKeep())
	edit = mwLastEdit(t, tb)
	if edit.Text != texts.LeadsPrompt || !mwHasButton(edit.Inline, messages.CBWizardKeep()) {
		t.Fatalf("edit leads screen = %q %v", edit.Text, edit.Inline)
	}

	mwTap(t, tb, messages.CBWizardKeep())
	mwTap(t, tb, messages.CBWizardSave())

	stored := tb.Med(seed.ID)
	if stored.Status != domain.MedStatusActive {
		t.Fatalf("status = %q, want active", stored.Status)
	}

	if !stored.CreatedAt.Equal(seed.CreatedAt.Truncate(time.Second)) {
		t.Fatalf("created at = %v, want %v", stored.CreatedAt, seed.CreatedAt)
	}

	if stored.Note != mwNoteText || stored.DayPattern != domain.DayPatternEveryDay {
		t.Fatalf("stored medication = %+v", stored)
	}

	if len(stored.CustomLeads) != 2 || stored.CustomLeads[0] != mwLeadHour || stored.CustomLeads[1] != mwLeadQuarter {
		t.Fatalf("custom leads = %v", stored.CustomLeads)
	}

	if len(stored.Times) != 2 {
		t.Fatalf("times = %d, want 2", len(stored.Times))
	}

	if stored.Times[0].Clock != mwClock(t, mwEveningClock) || stored.Times[1].Clock != mwClock(t, mwNoonClock) {
		t.Fatalf("times = %+v", stored.Times)
	}

	if sent := mwLastSent(t, tb); sent.Text != texts.SavedEdit || sent.Reply == nil {
		t.Fatalf("saved edit = %q %v", sent.Text, sent.Reply)
	}

	if tb.Triggers() != 1 {
		t.Fatalf("triggers = %d, want 1", tb.Triggers())
	}
}

func TestMedWizardRejections(t *testing.T) {
	texts := messages.WizardRU()

	cases := []mwRejection{
		{
			name:  "empty name",
			setup: mwStartAdd,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, " ")
			},
			want:  texts.BadName,
			state: domain.DialogMedName,
		},
		{
			name:  "long name",
			setup: mwStartAdd,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, strings.Repeat("а", mwLongNameRunes))
			},
			want:  texts.BadName,
			state: domain.DialogMedName,
		},
		{
			name: "long note",
			setup: func(t *testing.T, tb *testBot) {
				mwStartAdd(t, tb)
				mwSend(t, tb, mwMedName)
			},
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, strings.Repeat("а", mwLongNoteRunes))
			},
			want:  texts.BadNote,
			state: domain.DialogMedNote,
		},
		{
			name:  "bad clock",
			setup: mwWalkTimes,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, "24:00")
			},
			want:  texts.BadTime,
			state: domain.DialogMedTimes,
		},
		{
			name: "duplicate clock",
			setup: func(t *testing.T, tb *testBot) {
				mwWalkTimes(t, tb)
				mwSend(t, tb, mwMorningClock)
			},
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, mwMorningClock)
			},
			want:  texts.DupTime,
			state: domain.DialogMedTimes,
		},
		{
			name: "thirteenth time",
			setup: func(t *testing.T, tb *testBot) {
				mwWalkTimes(t, tb)
				for hour := 1; hour <= mwTimesInDay; hour++ {
					mwSend(t, tb, fmt.Sprintf("%02d:00", hour))
				}
			},
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, fmt.Sprintf("%02d:00", mwTimesInDay+1))
			},
			want:  texts.TooManyTimes,
			state: domain.DialogMedTimes,
		},
		{
			name:  "long dose",
			setup: mwWalkTimes,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, mwMorningClock+" "+strings.Repeat("а", mwLongDoseRunes))
			},
			want:  texts.DoseTooLong,
			state: domain.DialogMedTimes,
		},
		{
			name:  "bad start date",
			setup: mwWalkStart,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, mwBadDateText)
			},
			want:  texts.BadDate,
			state: domain.DialogMedStartDate,
		},
		{
			name: "end before start",
			setup: func(t *testing.T, tb *testBot) {
				mwWalkStart(t, tb)
				mwSend(t, tb, mwStartDateText)
			},
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, "28.02.2027")
			},
			want:  texts.DateOrder,
			state: domain.DialogMedEndDate,
		},
		{
			name:  "end in the past",
			setup: mwWalkEnd,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, mwYesterday(t))
			},
			want:  texts.DatePast,
			state: domain.DialogMedEndDate,
		},
		{
			name:  "bad lead list",
			setup: mwWalkCustomLeads,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, "abc")
			},
			want:  texts.BadLeads,
			state: domain.DialogMedLeadsCustom,
		},
		{
			name:  "sixth lead",
			setup: mwWalkCustomLeads,
			send: func(t *testing.T, tb *testBot) {
				mwSend(t, tb, "1,2,3,4,5,6")
			},
			want:  texts.BadLeads,
			state: domain.DialogMedLeadsCustom,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := mwNewBot(t)
			tc.setup(t, tb)
			tc.send(t, tb)

			sent := mwLastSent(t, tb)
			if sent.Text != tc.want || sent.Inline != nil {
				t.Fatalf("answer = %q %v, want %q", sent.Text, sent.Inline, tc.want)
			}

			if state := mwDialogState(t, tb); state != tc.state {
				t.Fatalf("dialog state = %q, want %q", state, tc.state)
			}
		})
	}
}

func mwYesterday(t *testing.T) string {
	t.Helper()

	loc := time.FixedZone("MSK", mwMoscowOffsetSeconds)

	return domain.LocalDateIn(time.Now(), loc).AddDays(-1).FormatRU()
}

func mwTomorrow(t *testing.T) domain.LocalDate {
	t.Helper()

	loc := time.FixedZone("MSK", mwMoscowOffsetSeconds)

	return domain.LocalDateIn(time.Now(), loc).AddDays(1)
}

func TestMedWizardTimesDoneNeedsTime(t *testing.T) {
	tb := mwNewBot(t)

	mwWalkTimes(t, tb)
	mwTap(t, tb, messages.CBWizardTimesDone())

	if got := mwLastToast(t, tb); got != messages.WizardRU().BadTime {
		t.Fatalf("toast = %q, want %q", got, messages.WizardRU().BadTime)
	}

	if state := mwDialogState(t, tb); state != domain.DialogMedTimes {
		t.Fatalf("dialog state = %q, want times", state)
	}
}

func TestMedWizardDayPatterns(t *testing.T) {
	cases := []struct {
		name string
		tap  func(t *testing.T, tb *testBot)
		want domain.DayPatternKind
		mask domain.WeekdayMask
	}{
		{
			name: "every day button",
			tap: func(t *testing.T, tb *testBot) {
				mwTap(t, tb, messages.CBWizardDaysAll())
			},
			want: domain.DayPatternEveryDay,
			mask: 0,
		},
		{
			name: "all seven toggles",
			tap: func(t *testing.T, tb *testBot) {
				for index := range daysInWeek {
					mwTap(t, tb, messages.CBWizardDayToggle(index))
				}

				mwTap(t, tb, messages.CBWizardDaysDone())
			},
			want: domain.DayPatternWeekdays,
			mask: domain.AllWeekdaysMask,
		},
		{
			name: "done with empty selection",
			tap: func(t *testing.T, tb *testBot) {
				mwTap(t, tb, messages.CBWizardDaysDone())
			},
			want: domain.DayPatternEveryDay,
			mask: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := mwNewBot(t)

			mwWalkDays(t, tb)
			tc.tap(t, tb)
			mwFinishFrom(t, tb)

			meds, err := tb.Store.ListMedications(context.Background(), tb.ChatID, domain.MedStatusActive)
			if err != nil {
				t.Fatalf("list medications: %v", err)
			}

			if len(meds) != 1 {
				t.Fatalf("active medications = %d, want 1", len(meds))
			}

			if meds[0].DayPattern != tc.want || meds[0].WeekdayMask != tc.mask {
				t.Fatalf(
					"pattern = %q mask = %d, want %q %d",
					meds[0].DayPattern,
					meds[0].WeekdayMask,
					tc.want,
					tc.mask,
				)
			}
		})
	}
}

func TestMedWizardCustomLeads(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	mwWalkCustomLeads(t, tb)
	mwSend(t, tb, "15, 1ч, 1сут")

	sent := mwLastSent(t, tb)
	wantSummary := "Напоминать: за сутки, 1 час, 15 минут"
	if !strings.Contains(sent.Text, wantSummary) {
		t.Fatalf("summary = %q, want line %q", sent.Text, wantSummary)
	}

	if !mwHasButton(sent.Inline, messages.CBWizardSave()) {
		t.Fatal("summary has no save button")
	}

	mwTap(t, tb, messages.CBWizardSave())

	meds, err := tb.Store.ListMedications(context.Background(), tb.ChatID, domain.MedStatusActive)
	if err != nil {
		t.Fatalf("list medications: %v", err)
	}

	if len(meds) != 1 {
		t.Fatalf("active medications = %d, want 1", len(meds))
	}

	want := []int{1440, 60, 15}
	if len(meds[0].CustomLeads) != len(want) {
		t.Fatalf("custom leads = %v, want %v", meds[0].CustomLeads, want)
	}

	for index, lead := range want {
		if meds[0].CustomLeads[index] != lead {
			t.Fatalf("custom leads = %v, want %v", meds[0].CustomLeads, want)
		}
	}

	if saved := mwLastSent(t, tb); saved.Text != texts.SavedNew {
		t.Fatalf("saved text = %q, want %q", saved.Text, texts.SavedNew)
	}
}

func TestMedWizardRestartKeepsDraft(t *testing.T) {
	tb := mwNewBot(t)
	texts := messages.WizardRU()

	mwWalkSummary(t, tb)
	mwTap(t, tb, messages.CBWizardRestart())

	edit := mwLastEdit(t, tb)
	if edit.Text != texts.NamePrompt || edit.Inline != nil {
		t.Fatalf("restart screen = %q %v", edit.Text, edit.Inline)
	}

	mwSend(t, tb, mwSecondName)
	mwTap(t, tb, messages.CBWizardSkip())

	edit = mwLastEdit(t, tb)
	wantRow := texts.TimeRemoveLabel(mwClock(t, mwMorningClock), "")
	if got := mwButtonText(t, edit.Inline, messages.CBWizardTimeRemove(0)); got != wantRow {
		t.Fatalf("kept time row = %q, want %q", got, wantRow)
	}

	mwTap(t, tb, messages.CBWizardAbort())

	sent := mwLastSent(t, tb)
	if sent.Text != messages.CoreRU().CancelDone || sent.Reply == nil {
		t.Fatalf("abort answer = %q %v", sent.Text, sent.Reply)
	}

	count, err := tb.Store.CountMedications(context.Background(), tb.ChatID)
	if err != nil {
		t.Fatalf("count medications: %v", err)
	}

	if count != 0 {
		t.Fatalf("medications = %d, want 0", count)
	}

	if state := mwDialogState(t, tb); state != domain.DialogIdle {
		t.Fatalf("dialog state = %q, want idle", state)
	}

	if tb.Triggers() != 0 {
		t.Fatalf("triggers = %d, want 0", tb.Triggers())
	}
}

func TestMedWizardStaleCallbacks(t *testing.T) {
	tb := mwNewBot(t)

	mwStartAdd(t, tb)

	sentBefore := len(tb.Sent())
	editsBefore := len(tb.Edits())

	for _, data := range []string{
		messages.CBWizardSkip(),
		messages.CBWizardTimesDone(),
		messages.CBWizardSave(),
		messages.CBWizardDayToggle(0),
	} {
		mwTap(t, tb, data)

		if got := mwLastToast(t, tb); got != messages.CoreRU().StaleButton {
			t.Fatalf("toast for %q = %q, want stale", data, got)
		}
	}

	if len(tb.Sent()) != sentBefore || len(tb.Edits()) != editsBefore {
		t.Fatalf("stale callbacks changed messages: sent %d->%d edits %d->%d",
			sentBefore, len(tb.Sent()), editsBefore, len(tb.Edits()))
	}

	if state := mwDialogState(t, tb); state != domain.DialogMedName {
		t.Fatalf("dialog state = %q, want %q", state, domain.DialogMedName)
	}
}

func TestMedActionsIgnoreForeignMedication(t *testing.T) {
	tb := mwNewBot(t)

	tb.NewUser(mwChatOther)
	foreign := tb.SeedMed(domain.Medication{
		ChatID:     mwChatOther,
		Name:       mwSecondName,
		DayPattern: domain.DayPatternEveryDay,
		Times:      []domain.MedicationTime{{Clock: mwClock(t, mwMorningClock)}},
	})

	editsBefore := len(tb.Edits())

	for _, data := range []string{
		messages.CBMedCard(foreign.ID),
		messages.CBMedEdit(foreign.ID),
		messages.CBMedPause(foreign.ID),
		messages.CBMedUnpause(foreign.ID),
		messages.CBMedCancel(foreign.ID),
		messages.CBMedCancelYes(foreign.ID),
		messages.CBMedResume(foreign.ID),
	} {
		mwTap(t, tb, data)

		if got := mwLastToast(t, tb); got != messages.CoreRU().StaleButton {
			t.Fatalf("toast for %q = %q, want stale", data, got)
		}
	}

	if len(tb.Edits()) != editsBefore {
		t.Fatalf("foreign actions edited %d messages", len(tb.Edits())-editsBefore)
	}

	stored, err := tb.Store.GetMedication(context.Background(), mwChatOther, foreign.ID)
	if err != nil {
		t.Fatalf("load foreign medication: %v", err)
	}

	if stored.Status != domain.MedStatusActive {
		t.Fatalf("foreign status = %q, want active", stored.Status)
	}

	if tb.Triggers() != 0 {
		t.Fatalf("triggers = %d, want 0", tb.Triggers())
	}
}

func TestMedWizardLimit(t *testing.T) {
	texts := messages.WizardRU()

	t.Run("start", func(t *testing.T) {
		tb := mwNewBot(t)

		for index := range mwMedLimit {
			mwSeed(t, tb, fmt.Sprintf("Лекарство %02d", index), domain.MedStatusActive)
		}

		mwStartAdd(t, tb)

		sent := mwLastSent(t, tb)
		if sent.Text != texts.LimitReached || sent.Reply == nil {
			t.Fatalf("limit answer = %q %v", sent.Text, sent.Reply)
		}

		if state := mwDialogState(t, tb); state != domain.DialogIdle {
			t.Fatalf("dialog state = %q, want idle", state)
		}
	})

	t.Run("save", func(t *testing.T) {
		tb := mwNewBot(t)

		for index := range mwMedLimit - 1 {
			mwSeed(t, tb, fmt.Sprintf("Лекарство %02d", index), domain.MedStatusActive)
		}

		mwWalkSummary(t, tb)
		mwSeed(t, tb, "Последнее", domain.MedStatusActive)
		mwTap(t, tb, messages.CBWizardSave())

		if got := mwLastToast(t, tb); got != texts.LimitReached {
			t.Fatalf("toast = %q, want %q", got, texts.LimitReached)
		}

		count, err := tb.Store.CountMedications(context.Background(), tb.ChatID)
		if err != nil {
			t.Fatalf("count medications: %v", err)
		}

		if count != mwMedLimit {
			t.Fatalf("medications = %d, want %d", count, mwMedLimit)
		}

		if state := mwDialogState(t, tb); state != domain.DialogMedSummary {
			t.Fatalf("dialog state = %q, want summary", state)
		}
	})
}
