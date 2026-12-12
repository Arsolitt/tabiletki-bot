package domain

import "errors"

var ErrInvalidTransition = errors.New("invalid state transition")

type UserDeliveryStatus string

const (
	DeliveryOK      UserDeliveryStatus = "ok"
	DeliveryBlocked UserDeliveryStatus = "blocked"
)

func (s UserDeliveryStatus) Valid() bool {
	switch s {
	case DeliveryOK, DeliveryBlocked:
		return true
	default:
		return false
	}
}

func (s UserDeliveryStatus) CanTransition(to UserDeliveryStatus) bool {
	switch s {
	case DeliveryOK:
		return to == DeliveryBlocked
	case DeliveryBlocked:
		return to == DeliveryOK
	default:
		return false
	}
}

func (s UserDeliveryStatus) Transition(to UserDeliveryStatus) (UserDeliveryStatus, error) {
	if !s.CanTransition(to) {
		return s, ErrInvalidTransition
	}

	return to, nil
}

type MedicationStatus string

const (
	MedStatusActive    MedicationStatus = "active"
	MedStatusPaused    MedicationStatus = "paused"
	MedStatusCancelled MedicationStatus = "cancelled"
	MedStatusFinished  MedicationStatus = "finished"
)

func (s MedicationStatus) Valid() bool {
	switch s {
	case MedStatusActive, MedStatusPaused, MedStatusCancelled, MedStatusFinished:
		return true
	default:
		return false
	}
}

func (s MedicationStatus) CanTransition(to MedicationStatus) bool {
	switch s {
	case MedStatusActive:
		return to == MedStatusPaused || to == MedStatusCancelled || to == MedStatusFinished
	case MedStatusPaused:
		return to == MedStatusActive || to == MedStatusCancelled || to == MedStatusFinished
	case MedStatusCancelled, MedStatusFinished:
		return to == MedStatusActive
	default:
		return false
	}
}

func (s MedicationStatus) Transition(to MedicationStatus) (MedicationStatus, error) {
	if !s.CanTransition(to) {
		return s, ErrInvalidTransition
	}

	return to, nil
}

func (s MedicationStatus) IsArchived() bool {
	return s == MedStatusCancelled || s == MedStatusFinished
}

type IntakeStatus string

const (
	IntakePending  IntakeStatus = "pending"
	IntakeNotified IntakeStatus = "notified"
	IntakeTaken    IntakeStatus = "taken"
	IntakeSkipped  IntakeStatus = "skipped"
	IntakeMissed   IntakeStatus = "missed"
)

func (s IntakeStatus) Valid() bool {
	switch s {
	case IntakePending, IntakeNotified, IntakeTaken, IntakeSkipped, IntakeMissed:
		return true
	default:
		return false
	}
}

func (s IntakeStatus) CanTransition(to IntakeStatus) bool {
	switch s {
	case IntakePending:
		return to == IntakeNotified || to == IntakeTaken || to == IntakeSkipped || to == IntakeMissed
	case IntakeNotified:
		return to == IntakeTaken || to == IntakeSkipped || to == IntakeMissed
	case IntakeMissed:
		return to == IntakeTaken
	case IntakeTaken, IntakeSkipped:
		return false
	default:
		return false
	}
}

func (s IntakeStatus) Transition(to IntakeStatus) (IntakeStatus, error) {
	if !s.CanTransition(to) {
		return s, ErrInvalidTransition
	}

	return to, nil
}

func (s IntakeStatus) IsOpen() bool {
	return s == IntakePending || s == IntakeNotified
}

type ReminderStatus string

const (
	ReminderScheduled ReminderStatus = "scheduled"
	ReminderSent      ReminderStatus = "sent"
	ReminderCancelled ReminderStatus = "cancelled"
	ReminderExpired   ReminderStatus = "expired"
)

func (s ReminderStatus) Valid() bool {
	switch s {
	case ReminderScheduled, ReminderSent, ReminderCancelled, ReminderExpired:
		return true
	default:
		return false
	}
}

func (s ReminderStatus) CanTransition(to ReminderStatus) bool {
	switch s {
	case ReminderScheduled:
		return to == ReminderSent || to == ReminderCancelled || to == ReminderExpired
	case ReminderSent, ReminderCancelled, ReminderExpired:
		return false
	default:
		return false
	}
}

func (s ReminderStatus) Transition(to ReminderStatus) (ReminderStatus, error) {
	if !s.CanTransition(to) {
		return s, ErrInvalidTransition
	}

	return to, nil
}

type ReminderKind string

const (
	ReminderEarly  ReminderKind = "early"
	ReminderFinal  ReminderKind = "final"
	ReminderRepeat ReminderKind = "repeat"
	ReminderSnooze ReminderKind = "snooze"
)

func (k ReminderKind) Valid() bool {
	switch k {
	case ReminderEarly, ReminderFinal, ReminderRepeat, ReminderSnooze:
		return true
	default:
		return false
	}
}

type DialogState string

const (
	DialogIdle              DialogState = "idle"
	DialogOnboardTZ         DialogState = "onboard_tz"
	DialogOnboardTZSearch   DialogState = "onboard_tz_search"
	DialogOnboardTZConfirm  DialogState = "onboard_tz_confirm"
	DialogOnboardLead       DialogState = "onboard_lead"
	DialogSettingsTZ        DialogState = "settings_tz"
	DialogSettingsTZSearch  DialogState = "settings_tz_search"
	DialogSettingsTZConfirm DialogState = "settings_tz_confirm"
	DialogSettingsLead      DialogState = "settings_lead"
	DialogResetConfirm      DialogState = "reset_confirm"
	DialogMedName           DialogState = "med_name"
	DialogMedNote           DialogState = "med_note"
	DialogMedTimes          DialogState = "med_times"
	DialogMedDays           DialogState = "med_days"
	DialogMedStartDate      DialogState = "med_start_date"
	DialogMedEndDate        DialogState = "med_end_date"
	DialogMedLeads          DialogState = "med_leads"
	DialogMedLeadsCustom    DialogState = "med_leads_custom"
	DialogMedSummary        DialogState = "med_summary"
	DialogMedResumeEndDate  DialogState = "med_resume_end_date"
)

func (s DialogState) Valid() bool {
	switch s {
	case DialogIdle,
		DialogOnboardTZ,
		DialogOnboardTZSearch,
		DialogOnboardTZConfirm,
		DialogOnboardLead,
		DialogSettingsTZ,
		DialogSettingsTZSearch,
		DialogSettingsTZConfirm,
		DialogSettingsLead,
		DialogResetConfirm,
		DialogMedName,
		DialogMedNote,
		DialogMedTimes,
		DialogMedDays,
		DialogMedStartDate,
		DialogMedEndDate,
		DialogMedLeads,
		DialogMedLeadsCustom,
		DialogMedSummary,
		DialogMedResumeEndDate:
		return true
	default:
		return false
	}
}

func (s DialogState) CanTransition(to DialogState) bool {
	if to == DialogIdle || to == s {
		return true
	}

	switch s {
	case DialogIdle:
		return to == DialogOnboardTZ || to == DialogMedName || to == DialogMedResumeEndDate ||
			to == DialogSettingsTZ || to == DialogSettingsLead || to == DialogResetConfirm
	case DialogOnboardTZ:
		return to == DialogOnboardTZSearch || to == DialogOnboardTZConfirm
	case DialogOnboardTZSearch:
		return to == DialogOnboardTZConfirm
	case DialogOnboardTZConfirm:
		return to == DialogOnboardTZ || to == DialogOnboardLead
	case DialogSettingsTZ:
		return to == DialogSettingsTZSearch || to == DialogSettingsTZConfirm
	case DialogSettingsTZSearch:
		return to == DialogSettingsTZConfirm
	case DialogSettingsTZConfirm:
		return to == DialogSettingsTZ
	case DialogMedName:
		return to == DialogMedNote
	case DialogMedNote:
		return to == DialogMedTimes
	case DialogMedTimes:
		return to == DialogMedDays
	case DialogMedDays:
		return to == DialogMedStartDate
	case DialogMedStartDate:
		return to == DialogMedEndDate
	case DialogMedEndDate:
		return to == DialogMedLeads
	case DialogMedLeads:
		return to == DialogMedLeadsCustom || to == DialogMedSummary
	case DialogMedLeadsCustom:
		return to == DialogMedSummary
	case DialogMedSummary:
		return to == DialogMedName
	case DialogOnboardLead, DialogSettingsLead, DialogResetConfirm, DialogMedResumeEndDate:
		return false
	default:
		return false
	}
}

func (s DialogState) Transition(to DialogState) (DialogState, error) {
	if !s.CanTransition(to) {
		return s, ErrInvalidTransition
	}

	return to, nil
}
