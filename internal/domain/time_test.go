package domain

import (
	"errors"
	"testing"
	"time"
)

const (
	eastOffset = 3 * 60 * 60
	westOffset = -5 * 60 * 60
)

func TestParseLocalDateISO(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    LocalDate
	}{
		{name: "plain date", input: "2026-03-05", want: LocalDate{Year: 2026, Month: time.March, Day: 5}},
		{name: "leap day", input: "2024-02-29", want: LocalDate{Year: 2024, Month: time.February, Day: 29}},
		{name: "not a leap year", input: "2025-02-29", wantErr: ErrBadDate},
		{name: "april has thirty days", input: "2026-04-31", wantErr: ErrBadDate},
		{name: "month out of range", input: "2026-13-01", wantErr: ErrBadDate},
		{name: "day zero", input: "2026-01-00", wantErr: ErrBadDate},
		{name: "short month", input: "2026-1-05", wantErr: ErrBadDate},
		{name: "four digits required", input: "26-01-05", wantErr: ErrBadDate},
		{name: "no separators", input: "20260105", wantErr: ErrBadDate},
		{name: "surrounding spaces", input: " 2026-01-05 ", wantErr: ErrBadDate},
		{name: "empty", input: "", wantErr: ErrBadDate},
		{name: "text", input: "abc", wantErr: ErrBadDate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLocalDateISO(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseLocalDateISO(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("ParseLocalDateISO(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseLocalDateRU(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    LocalDate
	}{
		{name: "plain date", input: "05.03.2026", want: LocalDate{Year: 2026, Month: time.March, Day: 5}},
		{name: "leap day", input: "29.02.2024", want: LocalDate{Year: 2024, Month: time.February, Day: 29}},
		{name: "not a leap year", input: "29.02.2025", wantErr: ErrBadDate},
		{name: "april has thirty days", input: "31.04.2026", wantErr: ErrBadDate},
		{name: "month out of range", input: "01.13.2026", wantErr: ErrBadDate},
		{name: "day zero", input: "00.01.2026", wantErr: ErrBadDate},
		{name: "single digit day", input: "5.03.2026", wantErr: ErrBadDate},
		{name: "surrounding spaces", input: "  05.03.2026 ", want: LocalDate{Year: 2026, Month: time.March, Day: 5}},
		{name: "no separators", input: "05032026", wantErr: ErrBadDate},
		{name: "empty", input: "", wantErr: ErrBadDate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLocalDateRU(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseLocalDateRU(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("ParseLocalDateRU(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestLocalDateString(t *testing.T) {
	tests := []struct {
		iso  string
		ru   string
		date LocalDate
	}{
		{date: LocalDate{Year: 2026, Month: time.March, Day: 5}, iso: "2026-03-05", ru: "05.03.2026"},
		{date: LocalDate{Year: 2026, Month: time.January, Day: 2}, iso: "2026-01-02", ru: "02.01.2026"},
		{date: LocalDate{Year: 2024, Month: time.December, Day: 31}, iso: "2024-12-31", ru: "31.12.2024"},
	}

	for _, tt := range tests {
		if got := tt.date.String(); got != tt.iso {
			t.Errorf("%v.String() = %q, want %q", tt.date, got, tt.iso)
		}

		if got := tt.date.FormatRU(); got != tt.ru {
			t.Errorf("%v.FormatRU() = %q, want %q", tt.date, got, tt.ru)
		}
	}
}

func TestLocalDateAddDays(t *testing.T) {
	tests := []struct {
		name string
		date LocalDate
		days int
		want LocalDate
	}{
		{name: "across month end", date: LocalDate{Year: 2026, Month: time.January, Day: 31}, days: 1,
			want: LocalDate{Year: 2026, Month: time.February, Day: 1}},
		{name: "across leap day", date: LocalDate{Year: 2024, Month: time.February, Day: 28}, days: 1,
			want: LocalDate{Year: 2024, Month: time.February, Day: 29}},
		{name: "non-leap february", date: LocalDate{Year: 2026, Month: time.February, Day: 28}, days: 1,
			want: LocalDate{Year: 2026, Month: time.March, Day: 1}},
		{name: "across year end", date: LocalDate{Year: 2026, Month: time.December, Day: 31}, days: 1,
			want: LocalDate{Year: 2027, Month: time.January, Day: 1}},
		{name: "backwards across month start", date: LocalDate{Year: 2026, Month: time.March, Day: 1}, days: -1,
			want: LocalDate{Year: 2026, Month: time.February, Day: 28}},
		{name: "backwards across year start", date: LocalDate{Year: 2026, Month: time.January, Day: 1}, days: -1,
			want: LocalDate{Year: 2025, Month: time.December, Day: 31}},
		{name: "no shift", date: LocalDate{Year: 2026, Month: time.May, Day: 15}, days: 0,
			want: LocalDate{Year: 2026, Month: time.May, Day: 15}},
		{name: "thirty days", date: LocalDate{Year: 2026, Month: time.January, Day: 31}, days: 30,
			want: LocalDate{Year: 2026, Month: time.March, Day: 2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.date.AddDays(tt.days); got != tt.want {
				t.Errorf("%v.AddDays(%d) = %v, want %v", tt.date, tt.days, got, tt.want)
			}
		})
	}
}

func TestLocalDateCompare(t *testing.T) {
	tests := []struct {
		name string
		a    LocalDate
		b    LocalDate
		want int
	}{
		{name: "equal", a: LocalDate{Year: 2026, Month: time.March, Day: 5},
			b: LocalDate{Year: 2026, Month: time.March, Day: 5}, want: 0},
		{name: "year before", a: LocalDate{Year: 2025, Month: time.December, Day: 31},
			b: LocalDate{Year: 2026, Month: time.January, Day: 1}, want: -1},
		{name: "year after", a: LocalDate{Year: 2026, Month: time.January, Day: 1},
			b: LocalDate{Year: 2025, Month: time.December, Day: 31}, want: 1},
		{name: "month before", a: LocalDate{Year: 2026, Month: time.February, Day: 28},
			b: LocalDate{Year: 2026, Month: time.March, Day: 1}, want: -1},
		{name: "day after", a: LocalDate{Year: 2026, Month: time.March, Day: 6},
			b: LocalDate{Year: 2026, Month: time.March, Day: 5}, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Compare(tt.b); got != tt.want {
				t.Errorf("%v.Compare(%v) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestLocalDateWeekday(t *testing.T) {
	tests := []struct {
		date LocalDate
		want time.Weekday
	}{
		{date: LocalDate{Year: 2024, Month: time.February, Day: 29}, want: time.Thursday},
		{date: LocalDate{Year: 2000, Month: time.January, Day: 1}, want: time.Saturday},
		{date: LocalDate{Year: 2026, Month: time.December, Day: 12}, want: time.Saturday},
		{date: LocalDate{Year: 2026, Month: time.March, Day: 29}, want: time.Sunday},
	}

	for _, tt := range tests {
		if got := tt.date.Weekday(); got != tt.want {
			t.Errorf("%v.Weekday() = %v, want %v", tt.date, got, tt.want)
		}
	}
}

func TestLocalDateIsZero(t *testing.T) {
	tests := []struct {
		date LocalDate
		want bool
	}{
		{date: LocalDate{}, want: true},
		{date: LocalDate{Year: 2026, Month: time.January, Day: 1}, want: false},
		{date: LocalDate{Year: 2026}, want: false},
	}

	for _, tt := range tests {
		if got := tt.date.IsZero(); got != tt.want {
			t.Errorf("%v.IsZero() = %t, want %t", tt.date, got, tt.want)
		}
	}
}

func TestLocalDateIn(t *testing.T) {
	east := time.FixedZone("UTC+3", eastOffset)
	west := time.FixedZone("UTC-5", westOffset)

	tests := []struct {
		at   time.Time
		loc  *time.Location
		name string
		want LocalDate
	}{
		{name: "midnight boundary", at: time.Date(2025, time.December, 31, 21, 0, 0, 0, time.UTC), loc: east,
			want: LocalDate{Year: 2026, Month: time.January, Day: 1}},
		{name: "minute before midnight", at: time.Date(2025, time.December, 31, 20, 59, 0, 0, time.UTC), loc: east,
			want: LocalDate{Year: 2025, Month: time.December, Day: 31}},
		{name: "west of utc", at: time.Date(2026, time.January, 1, 3, 0, 0, 0, time.UTC), loc: west,
			want: LocalDate{Year: 2025, Month: time.December, Day: 31}},
		{name: "same zone", at: time.Date(2026, time.March, 5, 12, 0, 0, 0, time.UTC), loc: time.UTC,
			want: LocalDate{Year: 2026, Month: time.March, Day: 5}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LocalDateIn(tt.at, tt.loc); got != tt.want {
				t.Errorf("LocalDateIn(%s, %s) = %v, want %v", tt.at, tt.loc, got, tt.want)
			}
		})
	}
}

func TestParseClock(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		input   string
		want    LocalTime
	}{
		{name: "midnight", input: "00:00", want: LocalTime{Hour: 0, Minute: 0}},
		{name: "last minute", input: "23:59", want: LocalTime{Hour: 23, Minute: 59}},
		{name: "single digit hour", input: "9:05", want: LocalTime{Hour: 9, Minute: 5}},
		{name: "hour out of range", input: "24:00", wantErr: ErrBadTime},
		{name: "minute out of range", input: "12:60", wantErr: ErrBadTime},
		{name: "text", input: "abc", wantErr: ErrBadTime},
		{name: "no minutes", input: "09", wantErr: ErrBadTime},
		{name: "single digit minute", input: "9:5", wantErr: ErrBadTime},
		{name: "three digit hour", input: "009:00", wantErr: ErrBadTime},
		{name: "trailing space", input: "09:00 ", wantErr: ErrBadTime},
		{name: "empty", input: "", wantErr: ErrBadTime},
		{name: "signed hour", input: "+9:05", wantErr: ErrBadTime},
		{name: "seconds", input: "09:00:00", wantErr: ErrBadTime},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseClock(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseClock(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("ParseClock(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestLocalTimeString(t *testing.T) {
	tests := []struct {
		want  string
		clock LocalTime
	}{
		{clock: LocalTime{Hour: 9, Minute: 5}, want: "09:05"},
		{clock: LocalTime{}, want: "00:00"},
		{clock: LocalTime{Hour: 23, Minute: 59}, want: "23:59"},
		{clock: LocalTime{Hour: 0, Minute: 7}, want: "00:07"},
	}

	for _, tt := range tests {
		if got := tt.clock.String(); got != tt.want {
			t.Errorf("%v.String() = %q, want %q", tt.clock, got, tt.want)
		}
	}
}

func TestLocalTimeMinutesSinceMidnight(t *testing.T) {
	tests := []struct {
		clock LocalTime
		want  int
	}{
		{clock: LocalTime{Hour: 0, Minute: 0}, want: 0},
		{clock: LocalTime{Hour: 9, Minute: 5}, want: 545},
		{clock: LocalTime{Hour: 23, Minute: 59}, want: 1439},
	}

	for _, tt := range tests {
		if got := tt.clock.MinutesSinceMidnight(); got != tt.want {
			t.Errorf("%v.MinutesSinceMidnight() = %d, want %d", tt.clock, got, tt.want)
		}
	}
}

func TestLocalTimeCompare(t *testing.T) {
	tests := []struct {
		name string
		a    LocalTime
		b    LocalTime
		want int
	}{
		{name: "equal", a: LocalTime{Hour: 9, Minute: 0}, b: LocalTime{Hour: 9, Minute: 0}, want: 0},
		{name: "hour earlier", a: LocalTime{Hour: 8, Minute: 59}, b: LocalTime{Hour: 9, Minute: 0}, want: -1},
		{name: "hour later", a: LocalTime{Hour: 10, Minute: 0}, b: LocalTime{Hour: 9, Minute: 59}, want: 1},
		{name: "minute earlier", a: LocalTime{Hour: 9, Minute: 4}, b: LocalTime{Hour: 9, Minute: 5}, want: -1},
		{name: "minute later", a: LocalTime{Hour: 9, Minute: 6}, b: LocalTime{Hour: 9, Minute: 5}, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Compare(tt.b); got != tt.want {
				t.Errorf("%v.Compare(%v) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestWeekdayBit(t *testing.T) {
	tests := []struct {
		weekday time.Weekday
		want    WeekdayMask
	}{
		{weekday: time.Monday, want: 0b0000001},
		{weekday: time.Tuesday, want: 0b0000010},
		{weekday: time.Saturday, want: 0b0100000},
		{weekday: time.Sunday, want: 0b1000000},
	}

	for _, tt := range tests {
		if got := WeekdayBit(tt.weekday); got != tt.want {
			t.Errorf("WeekdayBit(%v) = %d, want %d", tt.weekday, got, tt.want)
		}
	}
}

func TestWeekdayMaskContains(t *testing.T) {
	mask := WeekdayBit(time.Monday) | WeekdayBit(time.Friday)

	if !mask.Contains(time.Monday) || !mask.Contains(time.Friday) {
		t.Errorf("%d does not contain its own bits", mask)
	}

	if mask.Contains(time.Sunday) {
		t.Errorf("%d contains Sunday", mask)
	}

	if !AllWeekdaysMask.Contains(time.Sunday) {
		t.Errorf("%d does not contain Sunday", AllWeekdaysMask)
	}
}

func TestWeekdayMaskToggle(t *testing.T) {
	mask := WeekdayBit(time.Monday) | WeekdayBit(time.Wednesday)

	toggled := mask.Toggle(time.Wednesday)
	if toggled.Contains(time.Wednesday) {
		t.Errorf("Toggle removed nothing from %d", mask)
	}

	if !toggled.Contains(time.Monday) {
		t.Errorf("Toggle removed Monday from %d", mask)
	}

	if restored := toggled.Toggle(time.Wednesday); restored != mask {
		t.Errorf("Toggle is not reversible: %d, want %d", restored, mask)
	}

	if added := mask.Toggle(time.Sunday); !added.Contains(time.Sunday) {
		t.Errorf("Toggle did not add Sunday to %d", mask)
	}
}

func TestWeekdayMaskIsEmpty(t *testing.T) {
	if !WeekdayMask(0).IsEmpty() {
		t.Error("zero mask is not empty")
	}

	if AllWeekdaysMask.IsEmpty() {
		t.Error("all weekdays mask is empty")
	}
}

func TestWeekdayMaskCount(t *testing.T) {
	tests := []struct {
		mask WeekdayMask
		want int
	}{
		{mask: 0, want: 0},
		{mask: WeekdayBit(time.Monday), want: 1},
		{mask: WeekdayBit(time.Monday) | WeekdayBit(time.Wednesday), want: 2},
		{mask: AllWeekdaysMask, want: 7},
	}

	for _, tt := range tests {
		if got := tt.mask.Count(); got != tt.want {
			t.Errorf("%d.Count() = %d, want %d", tt.mask, got, tt.want)
		}
	}
}

func TestDayPatternKindValid(t *testing.T) {
	tests := []struct {
		kind DayPatternKind
		want bool
	}{
		{kind: DayPatternEveryDay, want: true},
		{kind: DayPatternWeekdays, want: true},
		{kind: "", want: false},
		{kind: "every-day", want: false},
	}

	for _, tt := range tests {
		if got := tt.kind.Valid(); got != tt.want {
			t.Errorf("DayPatternKind(%q).Valid() = %t, want %t", tt.kind, got, tt.want)
		}
	}
}
