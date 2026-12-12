package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseLead(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    int
	}{
		{name: "zero", input: "0", want: 0},
		{name: "minutes", input: "15", want: 15},
		{name: "padded minutes", input: " 15 ", want: 15},
		{name: "minutes suffix", input: "30мин", want: 30},
		{name: "spaced minutes suffix", input: "30 мин", want: 30},
		{name: "hour suffix", input: "1ч", want: 60},
		{name: "spaced hour suffix", input: "2 ч", want: 120},
		{name: "two units", input: "1 ч 30 мин", want: 90},
		{name: "two units without spaces", input: "1ч30мин", want: 90},
		{name: "uppercase units", input: "1Ч 30МИН", want: 90},
		{name: "day suffix", input: "1д", want: 1440},
		{name: "day as hours", input: "24ч", want: 1440},
		{name: "day and hour", input: "1д 1ч", want: 1500},
		{name: "latin day", input: "1d", want: 1440},
		{name: "latin hour", input: "1h", want: 60},
		{name: "latin minute", input: "1m", want: 1},
		{name: "sutki", input: "1сут", want: 1440},
		{name: "chas", input: "1час", want: 60},
		{name: "maximum", input: "10080", want: MaxLeadMinutes},
		{name: "negative", input: "-5", wantErr: ErrLeadRange},
		{name: "above maximum", input: "10081", wantErr: ErrLeadRange},
		{name: "days above maximum", input: "8д", wantErr: ErrLeadRange},
		{name: "empty", input: "", wantErr: ErrBadLead},
		{name: "spaces", input: "   ", wantErr: ErrBadLead},
		{name: "text", input: "abc", wantErr: ErrBadLead},
		{name: "fraction", input: "1.5ч", wantErr: ErrBadLead},
		{name: "unknown unit", input: "1x", wantErr: ErrBadLead},
		{name: "unit only", input: "ч", wantErr: ErrBadLead},
		{name: "minutes above maximum", input: "10081м", wantErr: ErrLeadRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLead(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseLead(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("ParseLead(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseLeadList(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    []int
	}{
		{name: "comma semicolon space", input: "15, 1ч; 1д", want: []int{1440, 60, 15}},
		{name: "duplicates collapse", input: "15, 15", want: []int{15}},
		{name: "newlines", input: "15\n60", want: []int{60, 15}},
		{name: "mixed separators", input: "15;60,90", want: []int{90, 60, 15}},
		{name: "units in the list", input: "1ч 30мин, 15", want: []int{90, 15}},
		{name: "empty", input: "", want: nil},
		{name: "spaces", input: "   ", want: nil},
		{name: "empty fragments", input: "15, ,", want: []int{15}},
		{name: "too many values", input: "1,2,3,4,5,6", wantErr: ErrTooManyLeads},
		{name: "unparsable fragment", input: "15, abc", wantErr: ErrBadLead},
		{name: "out of range fragment", input: "15, 10081", wantErr: ErrLeadRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLeadList(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseLeadList(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("ParseLeadList(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseTimeAndDose(t *testing.T) {
	tests := []struct {
		wantErr  error
		name     string
		input    string
		wantDose string
		wantTime LocalTime
	}{
		{name: "clock only", input: "09:00", wantTime: LocalTime{Hour: 9, Minute: 0}, wantDose: ""},
		{name: "clock and dose", input: "09:00 1 таблетка", wantTime: LocalTime{Hour: 9, Minute: 0},
			wantDose: "1 таблетка"},
		{name: "hyphen separator", input: "09:00 - 1 таблетка", wantTime: LocalTime{Hour: 9, Minute: 0},
			wantDose: "1 таблетка"},
		{name: "dash separator", input: "09:00 — 1 таблетка", wantTime: LocalTime{Hour: 9, Minute: 0},
			wantDose: "1 таблетка"},
		{name: "single digit hour", input: "9:05 2 шт", wantTime: LocalTime{Hour: 9, Minute: 5}, wantDose: "2 шт"},
		{name: "extra spaces", input: "09:00   1 таблетка", wantTime: LocalTime{Hour: 9, Minute: 0},
			wantDose: "1 таблетка"},
		{name: "surrounding spaces", input: " 09:00 1 таблетка ", wantTime: LocalTime{Hour: 9, Minute: 0},
			wantDose: "1 таблетка"},
		{name: "empty dose after separator", input: "09:00 - ", wantTime: LocalTime{Hour: 9, Minute: 0},
			wantDose: ""},
		{name: "dose at limit", input: "09:00 " + strings.Repeat("я", MaxDoseRunes),
			wantTime: LocalTime{Hour: 9, Minute: 0}, wantDose: strings.Repeat("я", MaxDoseRunes)},
		{name: "dose over limit", input: "09:00 " + strings.Repeat("я", MaxDoseRunes+1), wantErr: ErrDoseTooLong},
		{name: "hour out of range", input: "25:00", wantErr: ErrBadTime},
		{name: "no space before dose", input: "09:00-1 таблетка", wantErr: ErrBadTime},
		{name: "empty", input: "", wantErr: ErrBadTime},
		{name: "text", input: "abc", wantErr: ErrBadTime},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock, dose, err := ParseTimeAndDose(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseTimeAndDose(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if clock != tt.wantTime {
				t.Errorf("ParseTimeAndDose(%q) clock = %v, want %v", tt.input, clock, tt.wantTime)
			}

			if dose != tt.wantDose {
				t.Errorf("ParseTimeAndDose(%q) dose = %q, want %q", tt.input, dose, tt.wantDose)
			}
		})
	}
}
