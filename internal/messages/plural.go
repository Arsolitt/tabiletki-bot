package messages

import "strconv"

const (
	minutesPerHour = 60
	minutesPerDay  = 1440
	pluralHundred  = 100
	pluralTen      = 10
	pluralOne      = 1
	pluralFewMin   = 2
	pluralFewMax   = 4
	pluralTeenMin  = 11
	pluralTeenMax  = 14
	pairOfDays     = 2
)

type pluralForms struct {
	one  string
	few  string
	many string
}

func PluralRU(n int, one, few, many string) string {
	value := n
	if value < 0 {
		value = -value
	}

	if mod := value % pluralHundred; mod >= pluralTeenMin && mod <= pluralTeenMax {
		return many
	}

	switch mod := value % pluralTen; {
	case mod == pluralOne:
		return one
	case mod >= pluralFewMin && mod <= pluralFewMax:
		return few
	default:
		return many
	}
}

func FormatInRU(minutes int) string {
	minutesForms := pluralForms{one: "минуту", few: "минуты", many: "минут"}
	hoursForms := pluralForms{one: "час", few: "часа", many: "часов"}

	return formatDurationRU(minutes, minutesForms, hoursForms)
}

func FormatLeadRU(minutes int) string {
	minutesForms := pluralForms{one: "минута", few: "минуты", many: "минут"}
	hoursForms := pluralForms{one: "час", few: "часа", many: "часов"}

	return formatDurationRU(minutes, minutesForms, hoursForms)
}

func formatDurationRU(minutes int, minutesForms, hoursForms pluralForms) string {
	daysForms := pluralForms{one: "день", few: "дня", many: "дней"}

	if minutes > 0 && minutes%minutesPerDay == 0 {
		switch days := minutes / minutesPerDay; days {
		case pluralOne:
			return "сутки"
		case pairOfDays:
			return "двое суток"
		default:
			return formatAmountRU(days, daysForms)
		}
	}

	if minutes > 0 && minutes%minutesPerHour == 0 {
		return formatAmountRU(minutes/minutesPerHour, hoursForms)
	}

	if minutes < minutesPerHour {
		return formatAmountRU(minutes, minutesForms)
	}

	return strconv.Itoa(minutes/minutesPerHour) + " ч " + strconv.Itoa(minutes%minutesPerHour) + " мин"
}

func formatAmountRU(n int, forms pluralForms) string {
	return strconv.Itoa(n) + " " + PluralRU(n, forms.one, forms.few, forms.many)
}
