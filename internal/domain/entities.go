package domain

import (
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrLimitReached = errors.New("limit reached")
	ErrForbidden    = errors.New("forbidden")
)

type Button struct {
	Text         string
	CallbackData string
}

type Command struct {
	Name        string
	Description string
}

type User struct {
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Timezone           string
	DeliveryStatus     UserDeliveryStatus
	ChatID             int64
	DefaultLeadMinutes int
}

type MedicationTime struct {
	Dose     string
	ID       int64
	Position int
	Clock    LocalTime
}

type Medication struct {
	CreatedAt   time.Time
	UpdatedAt   time.Time
	StartDate   *LocalDate
	EndDate     *LocalDate
	Name        string
	Note        string
	DayPattern  DayPatternKind
	Status      MedicationStatus
	Times       []MedicationTime
	CustomLeads []int
	ID          int64
	ChatID      int64
	WeekdayMask WeekdayMask
}

type Intake struct {
	ScheduledAt    time.Time
	CreatedAt      time.Time
	NotifiedAt     *time.Time
	ResolvedAt     *time.Time
	MissedAt       *time.Time
	MissedCutoffAt *time.Time
	Dose           string
	Status         IntakeStatus
	LocalDate      LocalDate
	Clock          LocalTime
	ID             int64
	ChatID         int64
	MedicationID   int64
}

func (i Intake) TakenLate() bool {
	return i.Status == IntakeTaken && i.MissedAt != nil
}

type Reminder struct {
	FireAt        time.Time
	CreatedAt     time.Time
	SentAt        *time.Time
	MessageID     *int64
	Kind          ReminderKind
	Status        ReminderStatus
	ID            int64
	ChatID        int64
	IntakeID      int64
	SnoozeGroupID int64
	LeadMinutes   int
	RepeatIndex   int
}

type ReminderMessageItem struct {
	ResolvedAt     *time.Time
	MissedAt       *time.Time
	MedName        string
	Dose           string
	Note           string
	IntakeStatus   IntakeStatus
	IntakeID       int64
	Position       int
	IsLastInCourse bool
}

func (i ReminderMessageItem) TakenLate() bool {
	return i.IntakeStatus == IntakeTaken && i.MissedAt != nil
}

type ReminderMessage struct {
	DeliveredAt       time.Time
	ScheduledAt       time.Time
	CreatedAt         time.Time
	Kind              ReminderKind
	Items             []ReminderMessageItem
	IntakeClock       LocalTime
	ID                int64
	ChatID            int64
	TelegramMessageID int
	LeadMinutes       int
}

func (m ReminderMessage) OpenItems() []ReminderMessageItem {
	var open []ReminderMessageItem

	for _, item := range m.Items {
		if item.IntakeStatus.IsOpen() {
			open = append(open, item)
		}
	}

	return open
}

type Dialog struct {
	UpdatedAt time.Time
	Payload   string
	State     DialogState
	ChatID    int64
}

type DayHistoryEntry struct {
	MedName   string
	Dose      string
	Status    IntakeStatus
	LocalDate LocalDate
	Clock     LocalTime
	TakenLate bool
}

type AdherenceStat struct {
	MedName      string
	Taken        int
	Due          int
	MedicationID int64
}

func (a AdherenceStat) Percent() int {
	if a.Due == 0 {
		return 0
	}

	percent := (a.Taken*percentScale + a.Due/roundHalf) / a.Due
	if percent < 0 {
		return 0
	}

	if percent > percentScale {
		return percentScale
	}

	return percent
}

type DueReminder struct {
	ScheduledAt    time.Time
	FireAt         time.Time
	Timezone       string
	MedName        string
	Dose           string
	Note           string
	Kind           ReminderKind
	DeliveryStatus UserDeliveryStatus
	LocalDate      LocalDate
	IntakeClock    LocalTime
	ReminderID     int64
	IntakeID       int64
	ChatID         int64
	MedicationID   int64
	SnoozeGroupID  int64
	LeadMinutes    int
	RepeatIndex    int
}
