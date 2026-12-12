package messages

import (
	"fmt"
	"strings"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const (
	daysInWeek          = 7
	commaSeparator      = ", "
	detailLinesOverhead = 6
)

type WizardTexts struct {
	NamePrompt        string
	NotePrompt        string
	TimesPrompt       string
	DaysPrompt        string
	StartPrompt       string
	EndPrompt         string
	LeadsPrompt       string
	CustomLeadsPrompt string
	ResumePrompt      string
	SummaryTitle      string

	BadName      string
	BadNote      string
	BadTime      string
	DupTime      string
	TooManyTimes string
	DoseTooLong  string
	BadDate      string
	DateOrder    string
	DatePast     string
	BadLeads     string
	LimitReached string

	SavedNew  string
	SavedEdit string

	ListTitle    string
	ListPaused   string
	ListEmpty    string
	ArchiveTitle string

	StatusActive    string
	StatusPaused    string
	StatusCancelled string
	StatusFinished  string

	PausedToast    string
	UnpausedToast  string
	CancelledToast string
	ResumedToast   string

	CancelCoursePromptFmt string
	YesCancel             string

	Next       string
	Skip       string
	Done       string
	EveryDay   string
	Save       string
	Restart    string
	Cancel     string
	NoDate     string
	Edit       string
	Pause      string
	Unpause    string
	CancelText string
	BackToList string
	Resume     string
	BackToArch string
	Archive    string
	Back       string

	LeadDefaultFmt string
	LeadCustom     string
	MedRowFmt      string

	SummaryNameFmt        string
	SummaryNoteFmt        string
	SummaryTimesTitle     string
	SummaryDaysFmt        string
	SummaryStartFmt       string
	SummaryEndFmt         string
	SummaryLeadsFmt       string
	SummaryLeadDefaultFmt string
	SummaryLeadCustomFmt  string
	StatusFmt             string
	TimeLineFmt           string
	TimeLineDoseFmt       string
	TimeRemoveFmt         string
	TimeRemoveDoseFmt     string
	DaySelectedFmt        string
	DayUnselectedFmt      string
	EndInclusiveFmt       string
	Endless               string
	DateNotSet            string
	EveryDayValue         string
	ArchivedCancelledFmt  string
	ArchivedFinishedFmt   string
}

func WizardRU() WizardTexts {
	return WizardTexts{
		NamePrompt:        "Как называется лекарство? Введите название.",
		NotePrompt:        "Добавьте заметку к лекарству или пропустите этот шаг.",
		TimesPrompt:       "Введите время приёма и дозу. Например: 09:00 или 09:00 1 таблетка.",
		DaysPrompt:        "Выберите дни приёма:",
		StartPrompt:       "С какого дня принимать? Введите дату в формате ДД.ММ.ГГГГ или пропустите шаг.",
		EndPrompt:         "До какого дня принимать? Введите дату в формате ДД.ММ.ГГГГ или пропустите шаг.",
		LeadsPrompt:       "Когда напоминать о приёме?",
		CustomLeadsPrompt: "Введите интервалы через запятую. Например: 15, 1ч, 30мин.",
		ResumePrompt:      "До какого дня возобновить курс? Введите дату в формате ДД.ММ.ГГГГ или нажмите «Без даты».",
		SummaryTitle:      "Проверьте:",

		BadName:      "Название — от 1 до 64 символов.",
		BadNote:      "Заметка — не длиннее 128 символов.",
		BadTime:      "Не понял время. Формат: ЧЧ:ММ, например 09:00 или 09:00 1 таблетка.",
		DupTime:      "Это время уже добавлено.",
		TooManyTimes: "Можно не больше 12 времён приёма.",
		DoseTooLong:  "Доза — не длиннее 32 символов.",
		BadDate:      "Не понял дату. Формат: ДД.ММ.ГГГГ, например 01.03.2027.",
		DateOrder:    "Дата окончания раньше даты начала.",
		DatePast:     "Эта дата уже прошла.",
		BadLeads:     "Не понял интервалы. Пример: 15, 1ч, 30мин.",
		LimitReached: "У вас уже 50 лекарств. Больше нельзя.",

		SavedNew:  "Лекарство сохранено.",
		SavedEdit: "Изменения сохранены.",

		ListTitle:    "Мои лекарства:",
		ListPaused:   "На паузе:",
		ListEmpty:    "У вас пока нет лекарств. Чтобы добавить, нажмите «Добавить лекарство».",
		ArchiveTitle: "Архив:",

		StatusActive:    "активен",
		StatusPaused:    "на паузе",
		StatusCancelled: "курс отменён",
		StatusFinished:  "курс завершён",

		PausedToast:    "Пауза включена.",
		UnpausedToast:  "Пауза снята.",
		CancelledToast: "Курс отменён.",
		ResumedToast:   "Курс возобновлён.",

		CancelCoursePromptFmt: "Отменить курс «%s»? Напоминания прекратятся, история сохранится.",
		YesCancel:             "🛑 Да, отменить",

		Next:       nextLabel,
		Skip:       skipLabel,
		Done:       emojiNext + " Готово",
		EveryDay:   "📅 Каждый день",
		Save:       "💾 Сохранить",
		Restart:    "🔄 Заполнить заново",
		Cancel:     cancelLabel,
		NoDate:     emojiNoDate + " Без даты",
		Edit:       emojiEdit + " Изменить",
		Pause:      emojiPause + " Пауза",
		Unpause:    emojiResume + " Снять паузу",
		CancelText: "🛑 Отменить курс",
		BackToList: emojiBack + " Назад к списку",
		Resume:     emojiResume + " Возобновить",
		BackToArch: emojiBack + " Назад в архив",
		Archive:    emojiArchive + " Архив",
		Back:       backLabel,

		LeadDefaultFmt: "⏰ По умолчанию (%s)",
		LeadCustom:     emojiEdit + " Свои интервалы",
		MedRowFmt:      "💊 %s",

		SummaryNameFmt:        "Название: %s",
		SummaryNoteFmt:        "Заметка: %s",
		SummaryTimesTitle:     "Время приёма:",
		SummaryDaysFmt:        "Дни: %s",
		SummaryStartFmt:       "Начало: %s",
		SummaryEndFmt:         "Окончание: %s",
		SummaryLeadsFmt:       "Напоминать: %s",
		SummaryLeadDefaultFmt: "по умолчанию (%s)",
		SummaryLeadCustomFmt:  "за %s",
		StatusFmt:             "Статус: %s",
		TimeLineFmt:           "• %s",
		TimeLineDoseFmt:       "• %s — %s",
		TimeRemoveFmt:         "❌ %s",
		TimeRemoveDoseFmt:     "❌ %s — %s",
		DaySelectedFmt:        "✅ %s",
		DayUnselectedFmt:      "⬜ %s",
		EndInclusiveFmt:       "%s (включительно)",
		Endless:               "бессрочно",
		DateNotSet:            "не задано",
		EveryDayValue:         "каждый день",
		ArchivedCancelledFmt:  "%s (курс отменён)",
		ArchivedFinishedFmt:   "%s (курс завершён)",
	}
}

func (t WizardTexts) Summary(med domain.Medication, defaultLead int) string {
	lines := append([]string{fmt.Sprintf(t.SummaryNameFmt, med.Name)}, t.detailLines(med, defaultLead)...)

	return strings.Join([]string{t.SummaryTitle, strings.Join(lines, lineSeparator)}, paragraphSeparator)
}

func (t WizardTexts) Card(med domain.Medication, defaultLead int) string {
	lines := append(t.detailLines(med, defaultLead), fmt.Sprintf(t.StatusFmt, t.StatusName(med.Status)))

	return strings.Join([]string{med.Name, strings.Join(lines, lineSeparator)}, paragraphSeparator)
}

func (t WizardTexts) ArchiveLabel(med domain.Medication) string {
	switch med.Status {
	case domain.MedStatusCancelled:
		return fmt.Sprintf(t.ArchivedCancelledFmt, med.Name)
	case domain.MedStatusFinished:
		return fmt.Sprintf(t.ArchivedFinishedFmt, med.Name)
	case domain.MedStatusActive, domain.MedStatusPaused:
		return med.Name
	default:
		return med.Name
	}
}

func (t WizardTexts) StatusName(status domain.MedicationStatus) string {
	switch status {
	case domain.MedStatusActive:
		return t.StatusActive
	case domain.MedStatusPaused:
		return t.StatusPaused
	case domain.MedStatusCancelled:
		return t.StatusCancelled
	case domain.MedStatusFinished:
		return t.StatusFinished
	default:
		return ""
	}
}

func (t WizardTexts) TimeLine(clock domain.LocalTime, dose string) string {
	if dose == "" {
		return fmt.Sprintf(t.TimeLineFmt, clock.String())
	}

	return fmt.Sprintf(t.TimeLineDoseFmt, clock.String(), dose)
}

func (t WizardTexts) TimeRemoveLabel(clock domain.LocalTime, dose string) string {
	if dose == "" {
		return fmt.Sprintf(t.TimeRemoveFmt, clock.String())
	}

	return fmt.Sprintf(t.TimeRemoveDoseFmt, clock.String(), dose)
}

func (t WizardTexts) DayNames() [daysInWeek]string {
	return [daysInWeek]string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"}
}

func (t WizardTexts) DayLabel(name string, selected bool) string {
	if selected {
		return fmt.Sprintf(t.DaySelectedFmt, name)
	}

	return fmt.Sprintf(t.DayUnselectedFmt, name)
}

func (t WizardTexts) DaysValue(med domain.Medication) string {
	if med.DayPattern != domain.DayPatternWeekdays {
		return t.EveryDayValue
	}

	names := t.DayNames()
	parts := make([]string, 0, daysInWeek)

	for index, name := range names {
		if med.WeekdayMask.Contains(weekdayAt(index)) {
			parts = append(parts, name)
		}
	}

	if len(parts) == 0 {
		return t.EveryDayValue
	}

	return strings.Join(parts, commaSeparator)
}

func (t WizardTexts) LeadsValue(custom []int, defaultLead int) string {
	if len(custom) == 0 {
		return fmt.Sprintf(t.SummaryLeadDefaultFmt, FormatLeadRU(defaultLead))
	}

	parts := make([]string, 0, len(custom))
	for _, lead := range custom {
		parts = append(parts, FormatLeadRU(lead))
	}

	return fmt.Sprintf(t.SummaryLeadCustomFmt, strings.Join(parts, commaSeparator))
}

func (t WizardTexts) detailLines(med domain.Medication, defaultLead int) []string {
	lines := make([]string, 0, len(med.Times)+detailLinesOverhead)

	if med.Note != "" {
		lines = append(lines, fmt.Sprintf(t.SummaryNoteFmt, med.Note))
	}

	lines = append(lines, t.SummaryTimesTitle)

	for _, slot := range med.Times {
		lines = append(lines, t.TimeLine(slot.Clock, slot.Dose))
	}

	lines = append(lines,
		fmt.Sprintf(t.SummaryDaysFmt, t.DaysValue(med)),
		fmt.Sprintf(t.SummaryStartFmt, t.dateValue(med.StartDate)),
		fmt.Sprintf(t.SummaryEndFmt, t.endValue(med.EndDate)),
		fmt.Sprintf(t.SummaryLeadsFmt, t.LeadsValue(med.CustomLeads, defaultLead)),
	)

	return lines
}

func (t WizardTexts) dateValue(date *domain.LocalDate) string {
	if date == nil {
		return t.DateNotSet
	}

	return date.FormatRU()
}

func (t WizardTexts) endValue(date *domain.LocalDate) string {
	if date == nil {
		return t.Endless
	}

	return fmt.Sprintf(t.EndInclusiveFmt, date.FormatRU())
}

func weekdayAt(index int) time.Weekday {
	return time.Weekday((index + 1) % daysInWeek)
}
