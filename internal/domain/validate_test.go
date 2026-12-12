package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func validMedication() Medication {
	return Medication{
		Name:       "Аторвастатин",
		Note:       "после еды",
		DayPattern: DayPatternEveryDay,
		Times: []MedicationTime{
			{Clock: LocalTime{Hour: 9, Minute: 0}, Dose: "1 таблетка"},
			{Clock: LocalTime{Hour: 21, Minute: 0}, Dose: "2 таблетки"},
		},
	}
}

func medicationWithTimes(count int) Medication {
	med := validMedication()
	med.Times = make([]MedicationTime, count)

	for i := range count {
		med.Times[i] = MedicationTime{Clock: LocalTime{Hour: i}}
	}

	return med
}

func TestValidateLeadMinutes(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		lead    int
	}{
		{name: "zero", lead: MinLeadMinutes, wantErr: nil},
		{name: "default", lead: DefaultLeadMinutes, wantErr: nil},
		{name: "maximum", lead: MaxLeadMinutes, wantErr: nil},
		{name: "below minimum", lead: -1, wantErr: ErrLeadRange},
		{name: "above maximum", lead: MaxLeadMinutes + 1, wantErr: ErrLeadRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateLeadMinutes(tt.lead); !errors.Is(err, tt.wantErr) {
				t.Errorf("ValidateLeadMinutes(%d) error = %v, want %v", tt.lead, err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeCustomLeads(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		leads   []int
		want    []int
	}{
		{name: "empty", leads: nil, want: nil},
		{name: "zero leads", leads: []int{}, want: nil},
		{name: "single", leads: []int{15}, want: []int{15}},
		{name: "sorted descending", leads: []int{15, 1440, 60}, want: []int{1440, 60, 15}},
		{name: "duplicates collapse", leads: []int{15, 15, 60, 60}, want: []int{60, 15}},
		{name: "zero allowed", leads: []int{0, 60}, want: []int{60, 0}},
		{name: "maximum count", leads: []int{1, 2, 3, 4, 5}, want: []int{5, 4, 3, 2, 1}},
		{name: "duplicates do not count", leads: []int{1, 1, 2, 2, 3, 3, 4, 4, 5}, want: []int{5, 4, 3, 2, 1}},
		{name: "too many", leads: []int{1, 2, 3, 4, 5, 6}, wantErr: ErrTooManyLeads},
		{name: "below range", leads: []int{-1}, wantErr: ErrLeadRange},
		{name: "above range", leads: []int{MaxLeadMinutes + 1}, wantErr: ErrLeadRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeCustomLeads(tt.leads)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NormalizeCustomLeads(%v) error = %v, want %v", tt.leads, err, tt.wantErr)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("NormalizeCustomLeads(%v) = %v, want %v", tt.leads, got, tt.want)
			}
		})
	}
}

func TestValidateName(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    string
	}{
		{name: "plain", input: "Аторвастатин", want: "Аторвастатин"},
		{name: "trimmed", input: "  Аторвастатин  ", want: "Аторвастатин"},
		{name: "at limit", input: strings.Repeat("я", MaxMedNameRunes), want: strings.Repeat("я", MaxMedNameRunes)},
		{name: "over limit", input: strings.Repeat("я", MaxMedNameRunes+1), wantErr: ErrNameTooLong},
		{name: "empty", input: "", wantErr: ErrNameEmpty},
		{name: "spaces", input: "   ", wantErr: ErrNameEmpty},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateName(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ValidateName(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("ValidateName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidateNote(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    string
	}{
		{name: "plain", input: "после еды", want: "после еды"},
		{name: "trimmed", input: "  после еды  ", want: "после еды"},
		{name: "empty", input: "", want: ""},
		{name: "spaces", input: "   ", want: ""},
		{name: "at limit", input: strings.Repeat("я", MaxMedNoteRunes), want: strings.Repeat("я", MaxMedNoteRunes)},
		{name: "over limit", input: strings.Repeat("я", MaxMedNoteRunes+1), wantErr: ErrNoteTooLong},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateNote(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ValidateNote(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("ValidateNote(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidateMedication(t *testing.T) {
	start := LocalDate{Year: 2026, Month: time.March, Day: 10}
	end := LocalDate{Year: 2026, Month: time.April, Day: 1}

	tests := []struct {
		wantErr error
		build   func() Medication
		name    string
	}{
		{name: "valid", build: validMedication},
		{name: "name at limit", build: func() Medication {
			med := validMedication()
			med.Name = strings.Repeat("я", MaxMedNameRunes)

			return med
		}},
		{name: "name over limit", build: func() Medication {
			med := validMedication()
			med.Name = strings.Repeat("я", MaxMedNameRunes+1)

			return med
		}, wantErr: ErrNameTooLong},
		{name: "name empty", build: func() Medication {
			med := validMedication()
			med.Name = "  "

			return med
		}, wantErr: ErrNameEmpty},
		{name: "note at limit", build: func() Medication {
			med := validMedication()
			med.Note = strings.Repeat("я", MaxMedNoteRunes)

			return med
		}},
		{name: "note over limit", build: func() Medication {
			med := validMedication()
			med.Note = strings.Repeat("я", MaxMedNoteRunes+1)

			return med
		}, wantErr: ErrNoteTooLong},
		{name: "times at limit", build: func() Medication {
			return medicationWithTimes(MaxIntakeTimesPerMed)
		}},
		{name: "times over limit", build: func() Medication {
			return medicationWithTimes(MaxIntakeTimesPerMed + 1)
		}, wantErr: ErrTooManyTimes},
		{name: "no times", build: func() Medication {
			return medicationWithTimes(0)
		}, wantErr: ErrTooManyTimes},
		{name: "repeated clock", build: func() Medication {
			med := validMedication()
			med.Times = []MedicationTime{
				{Clock: LocalTime{Hour: 9, Minute: 0}},
				{Clock: LocalTime{Hour: 9, Minute: 0}},
			}

			return med
		}, wantErr: ErrDupTime},
		{name: "dose at limit", build: func() Medication {
			med := validMedication()
			med.Times[0].Dose = strings.Repeat("я", MaxDoseRunes)

			return med
		}},
		{name: "dose over limit", build: func() Medication {
			med := validMedication()
			med.Times[0].Dose = strings.Repeat("я", MaxDoseRunes+1)

			return med
		}, wantErr: ErrDoseTooLong},
		{name: "weekdays with a mask", build: func() Medication {
			med := validMedication()
			med.DayPattern = DayPatternWeekdays
			med.WeekdayMask = WeekdayBit(time.Monday)

			return med
		}},
		{name: "weekdays without a mask", build: func() Medication {
			med := validMedication()
			med.DayPattern = DayPatternWeekdays

			return med
		}, wantErr: ErrNoWeekdays},
		{name: "unknown day pattern", build: func() Medication {
			med := validMedication()
			med.DayPattern = ""

			return med
		}, wantErr: ErrNoWeekdays},
		{name: "dates in order", build: func() Medication {
			med := validMedication()
			med.StartDate = &start
			med.EndDate = &end

			return med
		}},
		{name: "single day course", build: func() Medication {
			med := validMedication()
			med.StartDate = &start
			med.EndDate = &start

			return med
		}},
		{name: "start after end", build: func() Medication {
			med := validMedication()
			med.StartDate = &end
			med.EndDate = &start

			return med
		}, wantErr: ErrEndBeforeStart},
		{name: "only start date", build: func() Medication {
			med := validMedication()
			med.StartDate = &end

			return med
		}},
		{name: "only end date", build: func() Medication {
			med := validMedication()
			med.EndDate = &start

			return med
		}},
		{name: "custom leads", build: func() Medication {
			med := validMedication()
			med.CustomLeads = []int{1440, 60, 15}

			return med
		}},
		{name: "too many custom leads", build: func() Medication {
			med := validMedication()
			med.CustomLeads = []int{1, 2, 3, 4, 5, 6}

			return med
		}, wantErr: ErrTooManyLeads},
		{name: "custom lead out of range", build: func() Medication {
			med := validMedication()
			med.CustomLeads = []int{-1}

			return med
		}, wantErr: ErrLeadRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateMedication(tt.build()); !errors.Is(err, tt.wantErr) {
				t.Errorf("ValidateMedication() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
