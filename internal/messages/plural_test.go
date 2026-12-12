package messages

import "testing"

func TestPluralRU(t *testing.T) {
	tests := []struct {
		name    string
		minutes string
		hours   string
		days    string
		n       int
	}{
		{name: "zero", n: 0, minutes: "минут", hours: "часов", days: "дней"},
		{name: "one", n: 1, minutes: "минута", hours: "час", days: "день"},
		{name: "two", n: 2, minutes: "минуты", hours: "часа", days: "дня"},
		{name: "three", n: 3, minutes: "минуты", hours: "часа", days: "дня"},
		{name: "four", n: 4, minutes: "минуты", hours: "часа", days: "дня"},
		{name: "five", n: 5, minutes: "минут", hours: "часов", days: "дней"},
		{name: "eleven", n: 11, minutes: "минут", hours: "часов", days: "дней"},
		{name: "twelve", n: 12, minutes: "минут", hours: "часов", days: "дней"},
		{name: "fourteen", n: 14, minutes: "минут", hours: "часов", days: "дней"},
		{name: "twenty one", n: 21, minutes: "минута", hours: "час", days: "день"},
		{name: "twenty two", n: 22, minutes: "минуты", hours: "часа", days: "дня"},
		{name: "twenty five", n: 25, minutes: "минут", hours: "часов", days: "дней"},
		{name: "one hundred one", n: 101, minutes: "минута", hours: "час", days: "день"},
		{name: "one hundred eleven", n: 111, minutes: "минут", hours: "часов", days: "дней"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PluralRU(tt.n, "минута", "минуты", "минут"); got != tt.minutes {
				t.Errorf("PluralRU(%d, минута) = %q, want %q", tt.n, got, tt.minutes)
			}

			if got := PluralRU(tt.n, "час", "часа", "часов"); got != tt.hours {
				t.Errorf("PluralRU(%d, час) = %q, want %q", tt.n, got, tt.hours)
			}

			if got := PluralRU(tt.n, "день", "дня", "дней"); got != tt.days {
				t.Errorf("PluralRU(%d, день) = %q, want %q", tt.n, got, tt.days)
			}
		})
	}
}

func TestFormatInRU(t *testing.T) {
	tests := []struct {
		name    string
		want    string
		minutes int
	}{
		{name: "one", minutes: 1, want: "1 минуту"},
		{name: "two", minutes: 2, want: "2 минуты"},
		{name: "fifteen", minutes: 15, want: "15 минут"},
		{name: "forty five", minutes: 45, want: "45 минут"},
		{name: "one hour", minutes: 60, want: "1 час"},
		{name: "hour and rest", minutes: 80, want: "1 ч 20 мин"},
		{name: "hour and half", minutes: 90, want: "1 ч 30 мин"},
		{name: "two hours", minutes: 120, want: "2 часа"},
		{name: "one day", minutes: 1440, want: "сутки"},
		{name: "two days", minutes: 2880, want: "двое суток"},
		{name: "three days", minutes: 4320, want: "3 дня"},
		{name: "seven days", minutes: 10080, want: "7 дней"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatInRU(tt.minutes); got != tt.want {
				t.Errorf("FormatInRU(%d) = %q, want %q", tt.minutes, got, tt.want)
			}
		})
	}
}

func TestFormatLeadRU(t *testing.T) {
	tests := []struct {
		name    string
		want    string
		minutes int
	}{
		{name: "one", minutes: 1, want: "1 минута"},
		{name: "two", minutes: 2, want: "2 минуты"},
		{name: "fifteen", minutes: 15, want: "15 минут"},
		{name: "forty five", minutes: 45, want: "45 минут"},
		{name: "one hour", minutes: 60, want: "1 час"},
		{name: "hour and rest", minutes: 80, want: "1 ч 20 мин"},
		{name: "hour and half", minutes: 90, want: "1 ч 30 мин"},
		{name: "two hours", minutes: 120, want: "2 часа"},
		{name: "one day", minutes: 1440, want: "сутки"},
		{name: "two days", minutes: 2880, want: "двое суток"},
		{name: "three days", minutes: 4320, want: "3 дня"},
		{name: "seven days", minutes: 10080, want: "7 дней"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatLeadRU(tt.minutes); got != tt.want {
				t.Errorf("FormatLeadRU(%d) = %q, want %q", tt.minutes, got, tt.want)
			}
		})
	}
}
