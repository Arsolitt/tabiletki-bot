package schedule

import (
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestEffectiveLeads(t *testing.T) {
	tests := []struct {
		name        string
		customLeads []int
		want        []int
		defaultLead int
	}{
		{name: "default lead only", defaultLead: 15, want: []int{15}},
		{
			name:        "custom leads replace the default",
			customLeads: []int{1440, 60, 15},
			defaultLead: 15,
			want:        []int{1440, 60, 15},
		},
		{name: "single custom lead", customLeads: []int{30}, defaultLead: 15, want: []int{30}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			med := domain.Medication{CustomLeads: tt.customLeads, ID: 1}

			got := EffectiveLeads(med, tt.defaultLead)
			if len(got) != len(tt.want) {
				t.Fatalf("leads: got %v, want %v", got, tt.want)
			}

			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("lead %d: got %d, want %d", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestEffectiveLeadsReturnsACopy(t *testing.T) {
	med := domain.Medication{CustomLeads: []int{60, 15}, ID: 1}

	got := EffectiveLeads(med, 15)
	got[0] = 999

	if med.CustomLeads[0] != 60 {
		t.Fatalf("custom leads mutated: got %v", med.CustomLeads)
	}
}

func TestPlanByFireAtDefaultLead(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})

	got := PlanByFireAt(
		med,
		domain.DefaultLeadMinutes,
		loc,
		utcTime(time.May, 1, 0, 0),
		utcTime(time.May, 1, 12, 0),
	)

	assertPlanned(t, got, []plannedWant{{
		fireAt:       utcTime(time.May, 1, 5, 45),
		scheduledAt:  utcTime(time.May, 1, 6, 0),
		medicationID: 1,
		position:     1,
		lead:         domain.DefaultLeadMinutes,
		kind:         domain.ReminderFinal,
	}})
}

func TestPlanByFireAtIncludesWindowBounds(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
	fireAt := utcTime(time.May, 10, 5, 45)

	got := PlanByFireAt(med, domain.DefaultLeadMinutes, loc, fireAt, fireAt)

	assertPlanned(t, got, []plannedWant{{
		fireAt:       fireAt,
		scheduledAt:  utcTime(time.May, 10, 6, 0),
		medicationID: 1,
		position:     1,
		lead:         15,
		kind:         domain.ReminderFinal,
	}})
}

func TestPlanByFireAtConceptExample(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	start := date(time.May, 10)
	end := date(time.May, 10)

	tabletA := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
	tabletA.StartDate = &start
	tabletA.EndDate = &end

	tabletB := testMedication(2, domain.MedStatusActive, []domain.MedicationTime{intakeAt(2, 9)})
	tabletB.StartDate = &start
	tabletB.EndDate = &end

	injectionC := testMedication(3, domain.MedStatusActive, []domain.MedicationTime{intakeAt(3, 9)})
	injectionC.CustomLeads = []int{1440, 60, 15}
	injectionC.StartDate = &start
	injectionC.EndDate = &end

	from := utcTime(time.May, 9, 5, 0)
	to := utcTime(time.May, 10, 5, 59)

	sharedFire := utcTime(time.May, 10, 5, 45)
	plans := map[int64][]PlannedReminder{}

	for _, med := range []domain.Medication{tabletA, tabletB, injectionC} {
		plans[med.ID] = PlanByFireAt(med, domain.DefaultLeadMinutes, loc, from, to)
	}

	assertPlanned(t, plans[1], []plannedWant{{
		fireAt:       sharedFire,
		scheduledAt:  utcTime(time.May, 10, 6, 0),
		medicationID: 1,
		position:     1,
		lead:         15,
		kind:         domain.ReminderFinal,
	}})
	assertPlanned(t, plans[2], []plannedWant{{
		fireAt:       sharedFire,
		scheduledAt:  utcTime(time.May, 10, 6, 0),
		medicationID: 2,
		position:     2,
		lead:         15,
		kind:         domain.ReminderFinal,
	}})
	assertPlanned(t, plans[3], []plannedWant{
		{
			fireAt:       utcTime(time.May, 9, 6, 0),
			scheduledAt:  utcTime(time.May, 10, 6, 0),
			medicationID: 3,
			position:     3,
			lead:         1440,
			kind:         domain.ReminderEarly,
		},
		{
			fireAt:       utcTime(time.May, 10, 5, 0),
			scheduledAt:  utcTime(time.May, 10, 6, 0),
			medicationID: 3,
			position:     3,
			lead:         60,
			kind:         domain.ReminderEarly,
		},
		{
			fireAt:       sharedFire,
			scheduledAt:  utcTime(time.May, 10, 6, 0),
			medicationID: 3,
			position:     3,
			lead:         15,
			kind:         domain.ReminderFinal,
		},
	})

	shared := 0
	for _, planned := range plans {
		for _, row := range planned {
			if row.FireAt.Equal(sharedFire) {
				shared++
			}
		}
	}

	if shared != 3 {
		t.Errorf("shared fire time rows: got %d, want 3", shared)
	}
}

func TestPlanByFireAtSorts(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{
		intakeAt(1, 9),
		intakeAt(2, 10),
	})
	med.CustomLeads = []int{120, 60}

	got := PlanByFireAt(
		med,
		domain.DefaultLeadMinutes,
		loc,
		utcTime(time.May, 10, 0, 0),
		utcTime(time.May, 10, 12, 0),
	)

	assertPlanned(t, got, []plannedWant{
		{
			fireAt:       utcTime(time.May, 10, 4, 0),
			scheduledAt:  utcTime(time.May, 10, 6, 0),
			medicationID: 1,
			position:     1,
			lead:         120,
			kind:         domain.ReminderEarly,
		},
		{
			fireAt:       utcTime(time.May, 10, 5, 0),
			scheduledAt:  utcTime(time.May, 10, 6, 0),
			medicationID: 1,
			position:     1,
			lead:         60,
			kind:         domain.ReminderFinal,
		},
		{
			fireAt:       utcTime(time.May, 10, 5, 0),
			scheduledAt:  utcTime(time.May, 10, 7, 0),
			medicationID: 1,
			position:     2,
			lead:         120,
			kind:         domain.ReminderEarly,
		},
		{
			fireAt:       utcTime(time.May, 10, 6, 0),
			scheduledAt:  utcTime(time.May, 10, 7, 0),
			medicationID: 1,
			position:     2,
			lead:         60,
			kind:         domain.ReminderFinal,
		},
	})
}

func TestPlanByFireAtWeekdaysAndInclusiveDates(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	start := date(time.May, 4)
	end := date(time.May, 11)

	med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
	med.DayPattern = domain.DayPatternWeekdays
	med.WeekdayMask = domain.WeekdayBit(time.Monday)
	med.StartDate = &start
	med.EndDate = &end

	got := PlanByFireAt(
		med,
		domain.DefaultLeadMinutes,
		loc,
		utcTime(time.May, 3, 0, 0),
		utcTime(time.May, 11, 12, 0),
	)

	if len(got) != 2 {
		t.Fatalf("planned reminders: got %d, want 2", len(got))
	}

	wantDates := []domain.LocalDate{date(time.May, 4), date(time.May, 11)}
	for i, want := range wantDates {
		if got[i].LocalDate != want {
			t.Errorf("row %d date: got %s, want %s", i, got[i].LocalDate, want)
		}

		if !got[i].FireAt.Equal(utcTime(want.Month, want.Day, 5, 45)) {
			t.Errorf("row %d fire at: got %s", i, got[i].FireAt)
		}
	}
}

func TestPlanByFireAtSkipsNonActive(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	from := utcTime(time.May, 1, 0, 0)
	to := utcTime(time.May, 1, 12, 0)

	for _, status := range []domain.MedicationStatus{
		domain.MedStatusPaused,
		domain.MedStatusCancelled,
		domain.MedStatusFinished,
	} {
		med := testMedication(1, status, []domain.MedicationTime{intakeAt(1, 9)})

		if got := PlanByFireAt(med, domain.DefaultLeadMinutes, loc, from, to); got != nil {
			t.Errorf("status %q planned %d reminders, want none", status, len(got))
		}

		if got := PlanByIntakeTime(med, domain.DefaultLeadMinutes, loc, from, to); got != nil {
			t.Errorf("status %q planned %d reminders by intake time, want none", status, len(got))
		}
	}
}

func TestPlanByIntakeTimePlansPastFireTime(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
	med.CustomLeads = []int{1440}

	got := PlanByIntakeTime(
		med,
		domain.DefaultLeadMinutes,
		loc,
		utcTime(time.May, 10, 5, 50),
		utcTime(time.May, 10, 6, 10),
	)

	assertPlanned(t, got, []plannedWant{{
		fireAt:       utcTime(time.May, 9, 6, 0),
		scheduledAt:  utcTime(time.May, 10, 6, 0),
		medicationID: 1,
		position:     1,
		lead:         1440,
		kind:         domain.ReminderFinal,
	}})
}

func TestPlanByIntakeTimeExcludesFromAndPastTo(t *testing.T) {
	loc := mustLocation(t, "Europe/Moscow")
	med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})

	tests := []struct {
		from time.Time
		to   time.Time
		name string
	}{
		{
			name: "intake exactly at from",
			from: utcTime(time.May, 10, 6, 0),
			to:   utcTime(time.May, 10, 6, 10),
		},
		{
			name: "intake after to",
			from: utcTime(time.May, 10, 5, 0),
			to:   utcTime(time.May, 10, 5, 59),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PlanByIntakeTime(med, domain.DefaultLeadMinutes, loc, tt.from, tt.to); len(got) != 0 {
				t.Fatalf("planned reminders: got %d, want 0", len(got))
			}
		})
	}
}

func TestMatchesDate(t *testing.T) {
	start := date(time.May, 4)
	end := date(time.May, 11)

	tests := []struct {
		name string
		med  domain.Medication
		date domain.LocalDate
		want bool
	}{
		{
			name: "before start date",
			med:  domain.Medication{DayPattern: domain.DayPatternEveryDay, StartDate: &start, EndDate: &end},
			date: date(time.May, 3),
			want: false,
		},
		{
			name: "on start date",
			med:  domain.Medication{DayPattern: domain.DayPatternEveryDay, StartDate: &start, EndDate: &end},
			date: start,
			want: true,
		},
		{
			name: "on end date",
			med:  domain.Medication{DayPattern: domain.DayPatternEveryDay, StartDate: &start, EndDate: &end},
			date: end,
			want: true,
		},
		{
			name: "after end date",
			med:  domain.Medication{DayPattern: domain.DayPatternEveryDay, StartDate: &start, EndDate: &end},
			date: date(time.May, 12),
			want: false,
		},
		{
			name: "weekday inside the mask",
			med: domain.Medication{
				DayPattern:  domain.DayPatternWeekdays,
				WeekdayMask: domain.WeekdayBit(time.Wednesday),
			},
			date: date(time.May, 6),
			want: true,
		},
		{
			name: "weekday outside the mask",
			med: domain.Medication{
				DayPattern:  domain.DayPatternWeekdays,
				WeekdayMask: domain.WeekdayBit(time.Wednesday),
			},
			date: date(time.May, 4),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchesDate(tt.med, tt.date); got != tt.want {
				t.Fatalf("matches date: got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsLastIntakeOfCourse(t *testing.T) {
	end := date(time.May, 11)

	tests := []struct {
		name  string
		med   domain.Medication
		date  domain.LocalDate
		clock domain.LocalTime
		want  bool
	}{
		{
			name:  "no end date",
			med:   testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)}),
			date:  end,
			clock: clock(9, 0),
			want:  false,
		},
		{
			name: "single time on the end date",
			med: func() domain.Medication {
				med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
				med.EndDate = &end

				return med
			}(),
			date:  end,
			clock: clock(9, 0),
			want:  true,
		},
		{
			name: "first of two times",
			med: func() domain.Medication {
				med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{
					intakeAt(1, 9),
					intakeAt(2, 18),
				})
				med.EndDate = &end

				return med
			}(),
			date:  end,
			clock: clock(9, 0),
			want:  false,
		},
		{
			name: "last of two times",
			med: func() domain.Medication {
				med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{
					intakeAt(1, 9),
					intakeAt(2, 18),
				})
				med.EndDate = &end

				return med
			}(),
			date:  end,
			clock: clock(18, 0),
			want:  true,
		},
		{
			name: "monday before a later wednesday",
			med: func() domain.Medication {
				med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
				med.DayPattern = domain.DayPatternWeekdays
				med.WeekdayMask = domain.WeekdayBit(time.Monday) | domain.WeekdayBit(time.Wednesday)
				med.EndDate = &end

				return med
			}(),
			date:  date(time.May, 4),
			clock: clock(9, 0),
			want:  false,
		},
		{
			name: "wednesday is the last intake",
			med: func() domain.Medication {
				friday := date(time.May, 8)
				med := testMedication(1, domain.MedStatusActive, []domain.MedicationTime{intakeAt(1, 9)})
				med.DayPattern = domain.DayPatternWeekdays
				med.WeekdayMask = domain.WeekdayBit(time.Monday) | domain.WeekdayBit(time.Wednesday)
				med.EndDate = &friday

				return med
			}(),
			date:  date(time.May, 6),
			clock: clock(9, 0),
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsLastIntakeOfCourse(tt.med, tt.date, tt.clock); got != tt.want {
				t.Fatalf("last intake: got %v, want %v", got, tt.want)
			}
		})
	}
}
