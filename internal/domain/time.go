package domain

import (
	"cmp"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"time"
)

const (
	dateParts      = 3
	yearWidth      = 4
	shortWidth     = 2
	minWidth       = 1
	maxHour        = 23
	maxMinute      = 59
	minutesPerHour = 60
	minutesPerDay  = 1440
	firstDay       = 1
	weekdaysInWeek = 7
	sundayOffset   = 6
)

type LocalDate struct {
	Year  int
	Month time.Month
	Day   int
}

func ParseLocalDateISO(s string) (LocalDate, error) {
	parts := strings.Split(s, "-")
	if len(parts) != dateParts {
		return LocalDate{}, ErrBadDate
	}

	year, ok := parseDecimal(parts[0], yearWidth, yearWidth)
	if !ok {
		return LocalDate{}, ErrBadDate
	}

	month, ok := parseDecimal(parts[1], shortWidth, shortWidth)
	if !ok {
		return LocalDate{}, ErrBadDate
	}

	day, ok := parseDecimal(parts[2], shortWidth, shortWidth)
	if !ok {
		return LocalDate{}, ErrBadDate
	}

	return composeLocalDate(year, month, day)
}

func ParseLocalDateRU(s string) (LocalDate, error) {
	parts := strings.Split(strings.TrimSpace(s), ".")
	if len(parts) != dateParts {
		return LocalDate{}, ErrBadDate
	}

	day, ok := parseDecimal(parts[0], shortWidth, shortWidth)
	if !ok {
		return LocalDate{}, ErrBadDate
	}

	month, ok := parseDecimal(parts[1], shortWidth, shortWidth)
	if !ok {
		return LocalDate{}, ErrBadDate
	}

	year, ok := parseDecimal(parts[2], yearWidth, yearWidth)
	if !ok {
		return LocalDate{}, ErrBadDate
	}

	return composeLocalDate(year, month, day)
}

func LocalDateIn(t time.Time, loc *time.Location) LocalDate {
	local := t.In(loc)

	return LocalDate{Year: local.Year(), Month: local.Month(), Day: local.Day()}
}

func (d LocalDate) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

func (d LocalDate) FormatRU() string {
	return fmt.Sprintf("%02d.%02d.%04d", d.Day, int(d.Month), d.Year)
}

func (d LocalDate) AddDays(n int) LocalDate {
	shifted := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n)

	return LocalDate{Year: shifted.Year(), Month: shifted.Month(), Day: shifted.Day()}
}

func (d LocalDate) Compare(o LocalDate) int {
	if c := cmp.Compare(d.Year, o.Year); c != 0 {
		return c
	}

	if c := cmp.Compare(d.Month, o.Month); c != 0 {
		return c
	}

	return cmp.Compare(d.Day, o.Day)
}

func (d LocalDate) Weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Weekday()
}

func (d LocalDate) IsZero() bool {
	return d.Year == 0 && d.Month == 0 && d.Day == 0
}

type LocalTime struct {
	Hour   int
	Minute int
}

func ParseClock(s string) (LocalTime, error) {
	hourPart, minutePart, found := strings.Cut(s, ":")
	if !found {
		return LocalTime{}, ErrBadTime
	}

	hour, ok := parseDecimal(hourPart, minWidth, shortWidth)
	if !ok || hour > maxHour {
		return LocalTime{}, ErrBadTime
	}

	minute, ok := parseDecimal(minutePart, shortWidth, shortWidth)
	if !ok || minute > maxMinute {
		return LocalTime{}, ErrBadTime
	}

	return LocalTime{Hour: hour, Minute: minute}, nil
}

func (l LocalTime) String() string {
	return fmt.Sprintf("%02d:%02d", l.Hour, l.Minute)
}

func (l LocalTime) MinutesSinceMidnight() int {
	return l.Hour*minutesPerHour + l.Minute
}

func (l LocalTime) Compare(o LocalTime) int {
	if c := cmp.Compare(l.Hour, o.Hour); c != 0 {
		return c
	}

	return cmp.Compare(l.Minute, o.Minute)
}

type DayPatternKind string

const (
	DayPatternEveryDay DayPatternKind = "every_day"
	DayPatternWeekdays DayPatternKind = "weekdays"
)

func (k DayPatternKind) Valid() bool {
	switch k {
	case DayPatternEveryDay, DayPatternWeekdays:
		return true
	default:
		return false
	}
}

type WeekdayMask uint8

const AllWeekdaysMask WeekdayMask = 0x7F

func WeekdayBit(w time.Weekday) WeekdayMask {
	return WeekdayMask(1) << ((int(w) + sundayOffset) % weekdaysInWeek)
}

func (m WeekdayMask) Contains(w time.Weekday) bool {
	return m&WeekdayBit(w) != 0
}

func (m WeekdayMask) Toggle(w time.Weekday) WeekdayMask {
	return m ^ WeekdayBit(w)
}

func (m WeekdayMask) IsEmpty() bool {
	return m == 0
}

func (m WeekdayMask) Count() int {
	return bits.OnesCount8(uint8(m))
}

func composeLocalDate(year, month, day int) (LocalDate, error) {
	if month < int(time.January) || month > int(time.December) || day < firstDay {
		return LocalDate{}, ErrBadDate
	}

	if day > daysInMonth(year, time.Month(month)) {
		return LocalDate{}, ErrBadDate
	}

	return LocalDate{Year: year, Month: time.Month(month), Day: day}, nil
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func parseDecimal(s string, minWidth, maxWidth int) (int, bool) {
	if len(s) < minWidth || len(s) > maxWidth {
		return 0, false
	}

	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}

	value, err := strconv.Atoi(s)

	return value, err == nil
}
