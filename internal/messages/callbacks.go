package messages

import (
	"errors"
	"strconv"
	"strings"
)

const (
	PrefixOnboard  = "ob:"
	PrefixSettings = "st:"
	PrefixReset    = "rs:"
	PrefixMed      = "md:"
	PrefixWizard   = "wz:"
	PrefixReminder = "rm:"

	tagZone        = "tz"
	tagZoneConfirm = "tzc"
	tagZoneSearch  = "tzs"
	tagZoneBack    = "tzb"
	tagLead        = "ld"
	tagHome        = "home"
	tagYes         = "yes"
	tagNo          = "no"

	tagMedView      = "v"
	tagMedEdit      = "e"
	tagMedPause     = "p"
	tagMedUnpause   = "u"
	tagMedCancel    = "c"
	tagMedCancelYes = "cx"
	tagMedResume    = "r"
	tagMedList      = "l"
	tagMedArchive   = "a"

	tagWizardSkip       = "skip"
	tagWizardKeep       = "keep"
	tagWizardTimesDone  = "td"
	tagWizardTimeRemove = "tr"
	tagWizardDayToggle  = "dt"
	tagWizardDaysAll    = "da"
	tagWizardDaysDone   = "dd"
	tagWizardLeadCustom = "lc"
	tagWizardSave       = "sv"
	tagWizardRestart    = "rs"
	tagWizardAbort      = "ab"

	tagReminderOK        = "ok"
	tagReminderAll       = "all"
	tagReminderSkip      = "skp"
	tagReminderSnooze    = "snz"
	tagReminderSnoozeFor = "sd"
	tagReminderBack      = "bk"
)

const (
	callbackSeparator   = ":"
	reminderSingleParts = 2
	reminderDoubleParts = 3
)

var ErrBadCallback = errors.New("bad callback data")

type ReminderAction struct {
	Kind  string
	MsgID int64
	Arg   int64
}

func PrefixOf(data string) (string, bool) {
	var found string

	for _, prefix := range registeredPrefixes() {
		if len(prefix) > len(found) && strings.HasPrefix(data, prefix) {
			found = prefix
		}
	}

	return found, found != ""
}

func Parts(data string) []string {
	if prefix, ok := PrefixOf(data); ok {
		data = data[len(prefix):]
	}

	return strings.Split(data, callbackSeparator)
}

func CBOnboardZone(zone string) string {
	return PrefixOnboard + tagZone + callbackSeparator + zone
}

func CBOnboardZoneConfirm(zone string) string {
	return PrefixOnboard + tagZoneConfirm + callbackSeparator + zone
}

func CBOnboardZoneSearch() string {
	return PrefixOnboard + tagZoneSearch
}

func CBOnboardZoneBack() string {
	return PrefixOnboard + tagZoneBack
}

func CBOnboardLead(minutes int) string {
	return PrefixOnboard + tagLead + callbackSeparator + strconv.Itoa(minutes)
}

func CBSettingsZone() string {
	return PrefixSettings + tagZone
}

func CBSettingsZonePick(zone string) string {
	return PrefixSettings + tagZone + callbackSeparator + zone
}

func CBSettingsZoneConfirm(zone string) string {
	return PrefixSettings + tagZoneConfirm + callbackSeparator + zone
}

func CBSettingsZoneSearch() string {
	return PrefixSettings + tagZoneSearch
}

func CBSettingsZoneBack() string {
	return PrefixSettings + tagZoneBack
}

func CBSettingsLead() string {
	return PrefixSettings + tagLead
}

func CBSettingsLeadPick(minutes int) string {
	return PrefixSettings + tagLead + callbackSeparator + strconv.Itoa(minutes)
}

func CBSettingsHome() string {
	return PrefixSettings + tagHome
}

func CBResetYes() string {
	return PrefixReset + tagYes
}

func CBResetNo() string {
	return PrefixReset + tagNo
}

func CBMedCard(id int64) string {
	return medCallback(tagMedView, id)
}

func CBMedEdit(id int64) string {
	return medCallback(tagMedEdit, id)
}

func CBMedPause(id int64) string {
	return medCallback(tagMedPause, id)
}

func CBMedUnpause(id int64) string {
	return medCallback(tagMedUnpause, id)
}

func CBMedCancel(id int64) string {
	return medCallback(tagMedCancel, id)
}

func CBMedCancelYes(id int64) string {
	return medCallback(tagMedCancelYes, id)
}

func CBMedResume(id int64) string {
	return medCallback(tagMedResume, id)
}

func CBMedList(page int) string {
	return PrefixMed + tagMedList + callbackSeparator + strconv.Itoa(page)
}

func CBMedArchive(page int) string {
	return PrefixMed + tagMedArchive + callbackSeparator + strconv.Itoa(page)
}

func CBWizardSkip() string {
	return PrefixWizard + tagWizardSkip
}

func CBWizardKeep() string {
	return PrefixWizard + tagWizardKeep
}

func CBWizardTimesDone() string {
	return PrefixWizard + tagWizardTimesDone
}

func CBWizardTimeRemove(pos int) string {
	return PrefixWizard + tagWizardTimeRemove + callbackSeparator + strconv.Itoa(pos)
}

func CBWizardDayToggle(idx int) string {
	return PrefixWizard + tagWizardDayToggle + callbackSeparator + strconv.Itoa(idx)
}

func CBWizardDaysAll() string {
	return PrefixWizard + tagWizardDaysAll
}

func CBWizardDaysDone() string {
	return PrefixWizard + tagWizardDaysDone
}

func CBWizardLeadDefault() string {
	return PrefixWizard + tagLead
}

func CBWizardLeadCustom() string {
	return PrefixWizard + tagWizardLeadCustom
}

func CBWizardSave() string {
	return PrefixWizard + tagWizardSave
}

func CBWizardRestart() string {
	return PrefixWizard + tagWizardRestart
}

func CBWizardAbort() string {
	return PrefixWizard + tagWizardAbort
}

func CBReminderOK(msgID, intakeID int64) string {
	return PrefixReminder + tagReminderOK + callbackSeparator + formatID(msgID) +
		callbackSeparator + formatID(intakeID)
}

func CBReminderAll(msgID int64) string {
	return reminderCallback(tagReminderAll, msgID)
}

func CBReminderSkip(msgID int64) string {
	return reminderCallback(tagReminderSkip, msgID)
}

func CBReminderSnooze(msgID int64) string {
	return reminderCallback(tagReminderSnooze, msgID)
}

func CBReminderSnoozeFor(msgID int64, minutes int) string {
	return PrefixReminder + tagReminderSnoozeFor + callbackSeparator + formatID(msgID) +
		callbackSeparator + strconv.Itoa(minutes)
}

func CBReminderBack(msgID int64) string {
	return reminderCallback(tagReminderBack, msgID)
}

func ParseReminder(data string) (ReminderAction, error) {
	prefix, ok := PrefixOf(data)
	if !ok || prefix != PrefixReminder {
		return ReminderAction{}, ErrBadCallback
	}

	parts := Parts(data)
	if len(parts) == 0 {
		return ReminderAction{}, ErrBadCallback
	}

	switch parts[0] {
	case tagReminderOK:
		return parseReminderOK(parts)
	case tagReminderAll, tagReminderSkip, tagReminderSnooze, tagReminderBack:
		return parseReminderSingle(parts)
	case tagReminderSnoozeFor:
		return parseReminderSnoozeFor(parts)
	default:
		return ReminderAction{}, ErrBadCallback
	}
}

func parseReminderOK(parts []string) (ReminderAction, error) {
	if len(parts) != reminderDoubleParts {
		return ReminderAction{}, ErrBadCallback
	}

	msgID, err := parseID(parts[1])
	if err != nil {
		return ReminderAction{}, ErrBadCallback
	}

	intakeID, err := parseID(parts[2])
	if err != nil {
		return ReminderAction{}, ErrBadCallback
	}

	return ReminderAction{Kind: tagReminderOK, MsgID: msgID, Arg: intakeID}, nil
}

func parseReminderSingle(parts []string) (ReminderAction, error) {
	if len(parts) != reminderSingleParts {
		return ReminderAction{}, ErrBadCallback
	}

	msgID, err := parseID(parts[1])
	if err != nil {
		return ReminderAction{}, ErrBadCallback
	}

	return ReminderAction{Kind: parts[0], MsgID: msgID}, nil
}

func parseReminderSnoozeFor(parts []string) (ReminderAction, error) {
	if len(parts) != reminderDoubleParts {
		return ReminderAction{}, ErrBadCallback
	}

	msgID, err := parseID(parts[1])
	if err != nil {
		return ReminderAction{}, ErrBadCallback
	}

	minutes, err := parseID(parts[2])
	if err != nil || !validSnoozeMinutes(minutes) {
		return ReminderAction{}, ErrBadCallback
	}

	return ReminderAction{Kind: tagReminderSnoozeFor, MsgID: msgID, Arg: minutes}, nil
}

func validSnoozeMinutes(minutes int64) bool {
	return minutes == snoozeTenMinutes || minutes == snoozeThirtyMinutes || minutes == snoozeHourMinutes
}

func parseID(s string) (int64, error) {
	value, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, ErrBadCallback
	}

	return value, nil
}

func medCallback(tag string, id int64) string {
	return PrefixMed + tag + callbackSeparator + formatID(id)
}

func reminderCallback(tag string, msgID int64) string {
	return PrefixReminder + tag + callbackSeparator + formatID(msgID)
}

func formatID(id int64) string {
	return strconv.FormatInt(id, 10)
}

func registeredPrefixes() []string {
	return []string{PrefixOnboard, PrefixSettings, PrefixReset, PrefixMed, PrefixWizard, PrefixReminder}
}
