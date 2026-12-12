package domain

import (
	"errors"
	"testing"
)

func pairAllowed[T comparable](pairs [][2]T, from, to T) bool {
	for _, pair := range pairs {
		if pair[0] == from && pair[1] == to {
			return true
		}
	}

	return false
}

func checkMachine[T comparable](
	t *testing.T,
	states []T,
	want func(from, to T) bool,
	can func(from, to T) bool,
	transition func(from, to T) (T, error),
) {
	t.Helper()

	for _, from := range states {
		for _, to := range states {
			expected := want(from, to)

			if got := can(from, to); got != expected {
				t.Errorf("%v -> %v: CanTransition = %t, want %t", from, to, got, expected)
			}

			got, err := transition(from, to)

			if !expected {
				if !errors.Is(err, ErrInvalidTransition) {
					t.Errorf("%v -> %v: error = %v, want %v", from, to, err, ErrInvalidTransition)
				}

				if got != from {
					t.Errorf("%v -> %v: result = %v, want the unchanged %v", from, to, got, from)
				}

				continue
			}

			if err != nil {
				t.Errorf("%v -> %v: error = %v", from, to, err)
			}

			if got != to {
				t.Errorf("%v -> %v: result = %v, want %v", from, to, got, to)
			}
		}
	}
}

func TestUserDeliveryStatusValid(t *testing.T) {
	tests := []struct {
		status UserDeliveryStatus
		want   bool
	}{
		{status: DeliveryOK, want: true},
		{status: DeliveryBlocked, want: true},
		{status: "", want: false},
		{status: "sent", want: false},
	}

	for _, tt := range tests {
		if got := tt.status.Valid(); got != tt.want {
			t.Errorf("UserDeliveryStatus(%q).Valid() = %t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestUserDeliveryStatusTransitions(t *testing.T) {
	states := []UserDeliveryStatus{DeliveryOK, DeliveryBlocked}
	allowed := [][2]UserDeliveryStatus{
		{DeliveryOK, DeliveryBlocked},
		{DeliveryBlocked, DeliveryOK},
	}

	checkMachine(t, states,
		func(from, to UserDeliveryStatus) bool { return pairAllowed(allowed, from, to) },
		func(from, to UserDeliveryStatus) bool { return from.CanTransition(to) },
		func(from, to UserDeliveryStatus) (UserDeliveryStatus, error) { return from.Transition(to) },
	)
}

func TestMedicationStatusValid(t *testing.T) {
	tests := []struct {
		status MedicationStatus
		want   bool
	}{
		{status: MedStatusActive, want: true},
		{status: MedStatusPaused, want: true},
		{status: MedStatusCancelled, want: true},
		{status: MedStatusFinished, want: true},
		{status: "", want: false},
		{status: "archived", want: false},
	}

	for _, tt := range tests {
		if got := tt.status.Valid(); got != tt.want {
			t.Errorf("MedicationStatus(%q).Valid() = %t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestMedicationStatusTransitions(t *testing.T) {
	states := []MedicationStatus{
		MedStatusActive,
		MedStatusPaused,
		MedStatusCancelled,
		MedStatusFinished,
	}
	allowed := [][2]MedicationStatus{
		{MedStatusActive, MedStatusPaused},
		{MedStatusActive, MedStatusCancelled},
		{MedStatusActive, MedStatusFinished},
		{MedStatusPaused, MedStatusActive},
		{MedStatusPaused, MedStatusCancelled},
		{MedStatusPaused, MedStatusFinished},
		{MedStatusCancelled, MedStatusActive},
		{MedStatusFinished, MedStatusActive},
	}

	checkMachine(t, states,
		func(from, to MedicationStatus) bool { return pairAllowed(allowed, from, to) },
		func(from, to MedicationStatus) bool { return from.CanTransition(to) },
		func(from, to MedicationStatus) (MedicationStatus, error) { return from.Transition(to) },
	)
}

func TestMedicationStatusIsArchived(t *testing.T) {
	tests := []struct {
		status MedicationStatus
		want   bool
	}{
		{status: MedStatusActive, want: false},
		{status: MedStatusPaused, want: false},
		{status: MedStatusCancelled, want: true},
		{status: MedStatusFinished, want: true},
	}

	for _, tt := range tests {
		if got := tt.status.IsArchived(); got != tt.want {
			t.Errorf("MedicationStatus(%q).IsArchived() = %t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestIntakeStatusValid(t *testing.T) {
	tests := []struct {
		status IntakeStatus
		want   bool
	}{
		{status: IntakePending, want: true},
		{status: IntakeNotified, want: true},
		{status: IntakeTaken, want: true},
		{status: IntakeSkipped, want: true},
		{status: IntakeMissed, want: true},
		{status: "", want: false},
		{status: "done", want: false},
	}

	for _, tt := range tests {
		if got := tt.status.Valid(); got != tt.want {
			t.Errorf("IntakeStatus(%q).Valid() = %t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestIntakeStatusTransitions(t *testing.T) {
	states := []IntakeStatus{
		IntakePending,
		IntakeNotified,
		IntakeTaken,
		IntakeSkipped,
		IntakeMissed,
	}
	allowed := [][2]IntakeStatus{
		{IntakePending, IntakeNotified},
		{IntakePending, IntakeTaken},
		{IntakePending, IntakeSkipped},
		{IntakePending, IntakeMissed},
		{IntakeNotified, IntakeTaken},
		{IntakeNotified, IntakeSkipped},
		{IntakeNotified, IntakeMissed},
		{IntakeMissed, IntakeTaken},
	}

	checkMachine(t, states,
		func(from, to IntakeStatus) bool { return pairAllowed(allowed, from, to) },
		func(from, to IntakeStatus) bool { return from.CanTransition(to) },
		func(from, to IntakeStatus) (IntakeStatus, error) { return from.Transition(to) },
	)
}

func TestIntakeStatusIsOpen(t *testing.T) {
	tests := []struct {
		status IntakeStatus
		want   bool
	}{
		{status: IntakePending, want: true},
		{status: IntakeNotified, want: true},
		{status: IntakeTaken, want: false},
		{status: IntakeSkipped, want: false},
		{status: IntakeMissed, want: false},
	}

	for _, tt := range tests {
		if got := tt.status.IsOpen(); got != tt.want {
			t.Errorf("IntakeStatus(%q).IsOpen() = %t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestReminderStatusValid(t *testing.T) {
	tests := []struct {
		status ReminderStatus
		want   bool
	}{
		{status: ReminderScheduled, want: true},
		{status: ReminderSent, want: true},
		{status: ReminderCancelled, want: true},
		{status: ReminderExpired, want: true},
		{status: "", want: false},
		{status: "pending", want: false},
	}

	for _, tt := range tests {
		if got := tt.status.Valid(); got != tt.want {
			t.Errorf("ReminderStatus(%q).Valid() = %t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestReminderStatusTransitions(t *testing.T) {
	states := []ReminderStatus{
		ReminderScheduled,
		ReminderSent,
		ReminderCancelled,
		ReminderExpired,
	}
	allowed := [][2]ReminderStatus{
		{ReminderScheduled, ReminderSent},
		{ReminderScheduled, ReminderCancelled},
		{ReminderScheduled, ReminderExpired},
	}

	checkMachine(t, states,
		func(from, to ReminderStatus) bool { return pairAllowed(allowed, from, to) },
		func(from, to ReminderStatus) bool { return from.CanTransition(to) },
		func(from, to ReminderStatus) (ReminderStatus, error) { return from.Transition(to) },
	)
}

func TestReminderKindValid(t *testing.T) {
	tests := []struct {
		kind ReminderKind
		want bool
	}{
		{kind: ReminderEarly, want: true},
		{kind: ReminderFinal, want: true},
		{kind: ReminderRepeat, want: true},
		{kind: ReminderSnooze, want: true},
		{kind: "", want: false},
		{kind: "overdue", want: false},
	}

	for _, tt := range tests {
		if got := tt.kind.Valid(); got != tt.want {
			t.Errorf("ReminderKind(%q).Valid() = %t, want %t", tt.kind, got, tt.want)
		}
	}
}

func TestDialogStateValid(t *testing.T) {
	tests := []struct {
		state DialogState
		want  bool
	}{
		{state: DialogIdle, want: true},
		{state: DialogOnboardTZ, want: true},
		{state: DialogOnboardTZSearch, want: true},
		{state: DialogOnboardTZConfirm, want: true},
		{state: DialogOnboardLead, want: true},
		{state: DialogSettingsTZ, want: true},
		{state: DialogSettingsTZSearch, want: true},
		{state: DialogSettingsTZConfirm, want: true},
		{state: DialogSettingsLead, want: true},
		{state: DialogResetConfirm, want: true},
		{state: DialogMedName, want: true},
		{state: DialogMedNote, want: true},
		{state: DialogMedTimes, want: true},
		{state: DialogMedDays, want: true},
		{state: DialogMedStartDate, want: true},
		{state: DialogMedEndDate, want: true},
		{state: DialogMedLeads, want: true},
		{state: DialogMedLeadsCustom, want: true},
		{state: DialogMedSummary, want: true},
		{state: DialogMedResumeEndDate, want: true},
		{state: "", want: false},
		{state: "med_dose", want: false},
	}

	for _, tt := range tests {
		if got := tt.state.Valid(); got != tt.want {
			t.Errorf("DialogState(%q).Valid() = %t, want %t", tt.state, got, tt.want)
		}
	}
}

func TestDialogStateTransitions(t *testing.T) {
	states := []DialogState{
		DialogIdle,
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
		DialogMedResumeEndDate,
	}
	explicit := [][2]DialogState{
		{DialogIdle, DialogOnboardTZ},
		{DialogIdle, DialogMedName},
		{DialogIdle, DialogMedResumeEndDate},
		{DialogIdle, DialogSettingsTZ},
		{DialogIdle, DialogSettingsLead},
		{DialogIdle, DialogResetConfirm},
		{DialogOnboardTZ, DialogOnboardTZSearch},
		{DialogOnboardTZ, DialogOnboardTZConfirm},
		{DialogOnboardTZSearch, DialogOnboardTZConfirm},
		{DialogOnboardTZConfirm, DialogOnboardTZ},
		{DialogOnboardTZConfirm, DialogOnboardLead},
		{DialogSettingsTZ, DialogSettingsTZSearch},
		{DialogSettingsTZ, DialogSettingsTZConfirm},
		{DialogSettingsTZSearch, DialogSettingsTZConfirm},
		{DialogSettingsTZConfirm, DialogSettingsTZ},
		{DialogMedName, DialogMedNote},
		{DialogMedNote, DialogMedTimes},
		{DialogMedTimes, DialogMedDays},
		{DialogMedDays, DialogMedStartDate},
		{DialogMedStartDate, DialogMedEndDate},
		{DialogMedEndDate, DialogMedLeads},
		{DialogMedLeads, DialogMedLeadsCustom},
		{DialogMedLeads, DialogMedSummary},
		{DialogMedLeadsCustom, DialogMedSummary},
		{DialogMedSummary, DialogMedName},
	}

	checkMachine(t, states,
		func(from, to DialogState) bool {
			return to == from || to == DialogIdle || pairAllowed(explicit, from, to)
		},
		func(from, to DialogState) bool { return from.CanTransition(to) },
		func(from, to DialogState) (DialogState, error) { return from.Transition(to) },
	)
}
