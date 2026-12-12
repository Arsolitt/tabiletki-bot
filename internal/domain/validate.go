package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DefaultLeadMinutes    = 15
	MinLeadMinutes        = 0
	MaxLeadMinutes        = 10080
	MaxMedNameRunes       = 64
	MaxMedNoteRunes       = 128
	MaxDoseRunes          = 32
	MaxIntakeTimesPerMed  = 12
	MaxCustomLeadsPerMed  = 5
	MaxMedicationsPerUser = 50
	MaxMedsPerMessage     = 6
	MaxRepeats            = 3
	RepeatInterval        = 15 * time.Minute
	OverdueWindow         = 12 * time.Hour
	CallbackDataMaxBytes  = 64

	percentScale = 100
	roundHalf    = 2
)

var (
	ErrBadTime        = errors.New("invalid time")
	ErrBadDate        = errors.New("invalid date")
	ErrBadLead        = errors.New("invalid lead")
	ErrNameEmpty      = errors.New("name is empty")
	ErrNameTooLong    = errors.New("name too long")
	ErrNoteTooLong    = errors.New("note too long")
	ErrDoseTooLong    = errors.New("dose too long")
	ErrTooManyTimes   = errors.New("too many intake times")
	ErrDupTime        = errors.New("duplicate intake time")
	ErrNoWeekdays     = errors.New("no weekday selected")
	ErrEndBeforeStart = errors.New("end date before start date")
	ErrTooManyLeads   = errors.New("too many leads")
	ErrLeadRange      = errors.New("lead out of range")
)

func ValidateLeadMinutes(n int) error {
	if n < MinLeadMinutes || n > MaxLeadMinutes {
		return ErrLeadRange
	}

	return nil
}

func NormalizeCustomLeads(leads []int) ([]int, error) {
	if len(leads) == 0 {
		return nil, nil
	}

	seen := make(map[int]struct{}, len(leads))
	unique := make([]int, 0, len(leads))

	for _, lead := range leads {
		if err := ValidateLeadMinutes(lead); err != nil {
			return nil, err
		}

		if _, ok := seen[lead]; ok {
			continue
		}

		seen[lead] = struct{}{}
		unique = append(unique, lead)
	}

	if len(unique) > MaxCustomLeadsPerMed {
		return nil, ErrTooManyLeads
	}

	slices.Sort(unique)
	slices.Reverse(unique)

	return unique, nil
}

func ValidateName(s string) (string, error) {
	name := strings.TrimSpace(s)
	if name == "" {
		return "", ErrNameEmpty
	}

	if utf8.RuneCountInString(name) > MaxMedNameRunes {
		return "", ErrNameTooLong
	}

	return name, nil
}

func ValidateNote(s string) (string, error) {
	note := strings.TrimSpace(s)
	if utf8.RuneCountInString(note) > MaxMedNoteRunes {
		return "", ErrNoteTooLong
	}

	return note, nil
}

func ValidateMedication(m Medication) error {
	if _, err := ValidateName(m.Name); err != nil {
		return err
	}

	if _, err := ValidateNote(m.Note); err != nil {
		return err
	}

	if err := validateMedicationTimes(m.Times); err != nil {
		return err
	}

	if !m.DayPattern.Valid() {
		return ErrNoWeekdays
	}

	if m.DayPattern == DayPatternWeekdays && m.WeekdayMask.IsEmpty() {
		return ErrNoWeekdays
	}

	if m.StartDate != nil && m.EndDate != nil && m.StartDate.Compare(*m.EndDate) > 0 {
		return ErrEndBeforeStart
	}

	if _, err := NormalizeCustomLeads(m.CustomLeads); err != nil {
		return err
	}

	return nil
}

func validateMedicationTimes(times []MedicationTime) error {
	if len(times) == 0 || len(times) > MaxIntakeTimesPerMed {
		return ErrTooManyTimes
	}

	seen := make(map[LocalTime]struct{}, len(times))

	for _, intake := range times {
		if _, ok := seen[intake.Clock]; ok {
			return ErrDupTime
		}

		seen[intake.Clock] = struct{}{}

		if utf8.RuneCountInString(intake.Dose) > MaxDoseRunes {
			return ErrDoseTooLong
		}
	}

	return nil
}
