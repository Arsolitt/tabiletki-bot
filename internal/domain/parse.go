package domain

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const unitMinute = 1

func ParseTimeAndDose(s string) (LocalTime, string, error) {
	trimmed := strings.TrimSpace(s)

	var clockPart, dosePart string

	idx := strings.IndexFunc(trimmed, unicode.IsSpace)
	if idx < 0 {
		clockPart = trimmed
	} else {
		clockPart = trimmed[:idx]
		dosePart = strings.TrimSpace(trimmed[idx:])
	}

	clock, err := ParseClock(clockPart)
	if err != nil {
		return LocalTime{}, "", err
	}

	dose := trimDoseSeparator(dosePart)
	if utf8.RuneCountInString(dose) > MaxDoseRunes {
		return LocalTime{}, "", ErrDoseTooLong
	}

	return clock, dose, nil
}

func ParseLead(s string) (int, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, ErrBadLead
	}

	if minutes, err := strconv.Atoi(trimmed); err == nil {
		return checkLead(minutes)
	}

	total, err := parseLeadDuration(trimmed)
	if err != nil {
		return 0, err
	}

	return checkLead(total)
}

func ParseLeadList(s string) ([]int, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	})

	leads := make([]int, 0, len(fields))

	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}

		lead, err := ParseLead(field)
		if err != nil {
			return nil, err
		}

		leads = append(leads, lead)
	}

	return NormalizeCustomLeads(leads)
}

func checkLead(minutes int) (int, error) {
	if err := ValidateLeadMinutes(minutes); err != nil {
		return 0, err
	}

	return minutes, nil
}

func parseLeadDuration(s string) (int, error) {
	runes := []rune(s)
	total := 0
	i := 0

	for i < len(runes) {
		i = skipSpaces(runes, i)
		if i == len(runes) {
			break
		}

		start := i

		for i < len(runes) && isDecimalDigit(runes[i]) {
			i++
		}

		if i == start {
			return 0, ErrBadLead
		}

		value, err := strconv.Atoi(string(runes[start:i]))
		if err != nil || value > MaxLeadMinutes {
			return 0, ErrLeadRange
		}

		i = skipSpaces(runes, i)
		unitStart := i

		for i < len(runes) && unicode.IsLetter(runes[i]) {
			i++
		}

		multiplier, ok := leadUnitMinutes(strings.ToLower(string(runes[unitStart:i])))
		if !ok {
			return 0, ErrBadLead
		}

		total += value * multiplier

		if total > MaxLeadMinutes {
			return 0, ErrLeadRange
		}
	}

	return total, nil
}

func leadUnitMinutes(unit string) (int, bool) {
	switch unit {
	case "д", "дн", "сут", "d":
		return minutesPerDay, true
	case "ч", "час", "h":
		return minutesPerHour, true
	case "м", "мин", "m":
		return unitMinute, true
	default:
		return 0, false
	}
}

func trimDoseSeparator(dose string) string {
	rest, found := strings.CutPrefix(dose, "-")
	if !found {
		rest, found = strings.CutPrefix(dose, "—")
	}

	if !found {
		return dose
	}

	return strings.TrimSpace(rest)
}

func skipSpaces(runes []rune, i int) int {
	for i < len(runes) && unicode.IsSpace(runes[i]) {
		i++
	}

	return i
}

func isDecimalDigit(r rune) bool {
	return r >= '0' && r <= '9'
}
