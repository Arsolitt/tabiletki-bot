package schedule

import (
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

func TestResolveLocalDateTimeWallClockRules(t *testing.T) {
	tests := []struct {
		want  time.Time
		name  string
		zone  string
		date  domain.LocalDate
		clock domain.LocalTime
	}{
		{
			name:  "new york spring gap",
			zone:  "America/New_York",
			date:  date(time.March, 8),
			clock: clock(2, 30),
			want:  utcTime(time.March, 8, 7, 30),
		},
		{
			name:  "berlin spring gap",
			zone:  "Europe/Berlin",
			date:  date(time.March, 29),
			clock: clock(2, 30),
			want:  utcTime(time.March, 29, 1, 30),
		},
		{
			name:  "new york fall overlap",
			zone:  "America/New_York",
			date:  date(time.November, 1),
			clock: clock(1, 30),
			want:  utcTime(time.November, 1, 5, 30),
		},
		{
			name:  "berlin fall overlap",
			zone:  "Europe/Berlin",
			date:  date(time.October, 25),
			clock: clock(2, 30),
			want:  utcTime(time.October, 25, 0, 30),
		},
		{
			name:  "moscow has no transitions",
			zone:  "Europe/Moscow",
			date:  date(time.June, 1),
			clock: clock(9, 0),
			want:  utcTime(time.June, 1, 6, 0),
		},
		{
			name:  "new york before spring transition",
			zone:  "America/New_York",
			date:  date(time.March, 8),
			clock: clock(1, 30),
			want:  utcTime(time.March, 8, 6, 30),
		},
		{
			name:  "new york after spring transition",
			zone:  "America/New_York",
			date:  date(time.March, 8),
			clock: clock(3, 30),
			want:  utcTime(time.March, 8, 7, 30),
		},
		{
			name:  "berlin before spring transition",
			zone:  "Europe/Berlin",
			date:  date(time.March, 29),
			clock: clock(1, 30),
			want:  utcTime(time.March, 29, 0, 30),
		},
		{
			name:  "berlin after spring transition",
			zone:  "Europe/Berlin",
			date:  date(time.March, 29),
			clock: clock(3, 30),
			want:  utcTime(time.March, 29, 1, 30),
		},
		{
			name:  "new york before fall transition",
			zone:  "America/New_York",
			date:  date(time.November, 1),
			clock: clock(0, 30),
			want:  utcTime(time.November, 1, 4, 30),
		},
		{
			name:  "new york after fall transition",
			zone:  "America/New_York",
			date:  date(time.November, 1),
			clock: clock(2, 30),
			want:  utcTime(time.November, 1, 7, 30),
		},
		{
			name:  "berlin before fall transition",
			zone:  "Europe/Berlin",
			date:  date(time.October, 25),
			clock: clock(0, 30),
			want:  utcTime(time.October, 24, 22, 30),
		},
		{
			name:  "berlin after fall transition",
			zone:  "Europe/Berlin",
			date:  date(time.October, 25),
			clock: clock(3, 30),
			want:  utcTime(time.October, 25, 2, 30),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc := mustLocation(t, tt.zone)

			got := ResolveLocalDateTime(tt.date, tt.clock, loc)
			if !got.Equal(tt.want) {
				t.Fatalf("resolved instant: got %s, want %s", got, tt.want)
			}

			if got.Location() != time.UTC {
				t.Errorf("resolved location: got %s, want UTC", got.Location())
			}
		})
	}
}
