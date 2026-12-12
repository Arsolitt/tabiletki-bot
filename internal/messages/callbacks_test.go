package messages

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"unicode"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const longZone = "America/Argentina/Rio_Gallegos"

func TestCallbackBuilders(t *testing.T) {
	maxID := strconv.FormatInt(math.MaxInt64, 10)

	tests := []struct {
		name string
		data string
		want string
	}{
		{name: "onboard zone", data: CBOnboardZone(longZone), want: "ob:tz:" + longZone},
		{name: "onboard zone confirm", data: CBOnboardZoneConfirm(longZone), want: "ob:tzc:" + longZone},
		{name: "onboard zone search", data: CBOnboardZoneSearch(), want: "ob:tzs"},
		{name: "onboard zone back", data: CBOnboardZoneBack(), want: "ob:tzb"},
		{name: "onboard lead", data: CBOnboardLead(15), want: "ob:ld:15"},
		{name: "settings zone", data: CBSettingsZone(), want: "st:tz"},
		{name: "settings zone pick", data: CBSettingsZonePick(longZone), want: "st:tz:" + longZone},
		{name: "settings zone confirm", data: CBSettingsZoneConfirm(longZone), want: "st:tzc:" + longZone},
		{name: "settings zone search", data: CBSettingsZoneSearch(), want: "st:tzs"},
		{name: "settings zone back", data: CBSettingsZoneBack(), want: "st:tzb"},
		{name: "settings lead", data: CBSettingsLead(), want: "st:ld"},
		{name: "settings lead pick", data: CBSettingsLeadPick(30), want: "st:ld:30"},
		{name: "settings home", data: CBSettingsHome(), want: "st:home"},
		{name: "reset yes", data: CBResetYes(), want: "rs:yes"},
		{name: "reset no", data: CBResetNo(), want: "rs:no"},
		{name: "med card", data: CBMedCard(math.MaxInt64), want: "md:v:" + maxID},
		{name: "med edit", data: CBMedEdit(math.MaxInt64), want: "md:e:" + maxID},
		{name: "med pause", data: CBMedPause(math.MaxInt64), want: "md:p:" + maxID},
		{name: "med unpause", data: CBMedUnpause(math.MaxInt64), want: "md:u:" + maxID},
		{name: "med cancel", data: CBMedCancel(math.MaxInt64), want: "md:c:" + maxID},
		{name: "med cancel yes", data: CBMedCancelYes(math.MaxInt64), want: "md:cx:" + maxID},
		{name: "med resume", data: CBMedResume(math.MaxInt64), want: "md:r:" + maxID},
		{name: "med list", data: CBMedList(3), want: "md:l:3"},
		{name: "med archive", data: CBMedArchive(2), want: "md:a:2"},
		{name: "wizard skip", data: CBWizardSkip(), want: "wz:skip"},
		{name: "wizard keep", data: CBWizardKeep(), want: "wz:keep"},
		{name: "wizard times done", data: CBWizardTimesDone(), want: "wz:td"},
		{name: "wizard time remove", data: CBWizardTimeRemove(2), want: "wz:tr:2"},
		{name: "wizard day toggle", data: CBWizardDayToggle(6), want: "wz:dt:6"},
		{name: "wizard days all", data: CBWizardDaysAll(), want: "wz:da"},
		{name: "wizard days done", data: CBWizardDaysDone(), want: "wz:dd"},
		{name: "wizard lead default", data: CBWizardLeadDefault(), want: "wz:ld"},
		{name: "wizard lead custom", data: CBWizardLeadCustom(), want: "wz:lc"},
		{name: "wizard save", data: CBWizardSave(), want: "wz:sv"},
		{name: "wizard restart", data: CBWizardRestart(), want: "wz:rs"},
		{name: "wizard abort", data: CBWizardAbort(), want: "wz:ab"},
		{name: "reminder ok", data: CBReminderOK(math.MaxInt64, math.MaxInt64), want: "rm:ok:" + maxID + ":" + maxID},
		{name: "reminder all", data: CBReminderAll(math.MaxInt64), want: "rm:all:" + maxID},
		{name: "reminder skip", data: CBReminderSkip(math.MaxInt64), want: "rm:skp:" + maxID},
		{name: "reminder snooze", data: CBReminderSnooze(math.MaxInt64), want: "rm:snz:" + maxID},
		{name: "reminder snooze for", data: CBReminderSnoozeFor(math.MaxInt64, 30), want: "rm:sd:" + maxID + ":30"},
		{name: "reminder back", data: CBReminderBack(math.MaxInt64), want: "rm:bk:" + maxID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.data != tt.want {
				t.Errorf("callback = %q, want %q", tt.data, tt.want)
			}

			if len(tt.data) > domain.CallbackDataMaxBytes {
				t.Errorf("callback length = %d, want at most %d", len(tt.data), domain.CallbackDataMaxBytes)
			}

			for index := range len(tt.data) {
				if tt.data[index] > unicode.MaxASCII {
					t.Errorf("callback %q has a non-ASCII byte at %d", tt.data, index)
				}
			}
		})
	}
}

func TestPrefixOf(t *testing.T) {
	prefixes := []string{PrefixOnboard, PrefixSettings, PrefixReset, PrefixMed, PrefixWizard, PrefixReminder}

	for _, prefix := range prefixes {
		t.Run(prefix, func(t *testing.T) {
			got, ok := PrefixOf(prefix + "tz")
			if !ok || got != prefix {
				t.Errorf("PrefixOf(%q) = %q, %t, want %q, true", prefix+"tz", got, ok, prefix)
			}
		})
	}

	for _, data := range []string{"", "xx:yy", "rm", "o", "md"} {
		if got, ok := PrefixOf(data); ok {
			t.Errorf("PrefixOf(%q) = %q, true, want false", data, got)
		}
	}
}

func TestParts(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []string
	}{
		{name: "onboard zone", data: "ob:tz:Europe/Moscow", want: []string{"tz", "Europe/Moscow"}},
		{name: "settings zone confirm", data: "st:tzc:" + longZone, want: []string{"tzc", longZone}},
		{name: "reset", data: "rs:yes", want: []string{"yes"}},
		{name: "med card", data: "md:v:12", want: []string{"v", "12"}},
		{name: "wizard days", data: "wz:dt:3", want: []string{"dt", "3"}},
		{name: "reminder ok", data: "rm:ok:5:9", want: []string{"ok", "5", "9"}},
		{name: "reminder back", data: "rm:bk:5", want: []string{"bk", "5"}},
		{name: "no prefix with separator", data: "a:b", want: []string{"a", "b"}},
		{name: "no prefix", data: "abc", want: []string{"abc"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parts(tt.data); !slices.Equal(got, tt.want) {
				t.Errorf("Parts(%q) = %q, want %q", tt.data, got, tt.want)
			}
		})
	}
}

func TestParseReminder(t *testing.T) {
	tests := []struct {
		name string
		data string
		want ReminderAction
	}{
		{name: "ok", data: CBReminderOK(42, 7), want: ReminderAction{Kind: "ok", MsgID: 42, Arg: 7}},
		{name: "all", data: CBReminderAll(42), want: ReminderAction{Kind: "all", MsgID: 42}},
		{name: "skip", data: CBReminderSkip(42), want: ReminderAction{Kind: "skp", MsgID: 42}},
		{name: "snooze", data: CBReminderSnooze(42), want: ReminderAction{Kind: "snz", MsgID: 42}},
		{name: "snooze ten", data: CBReminderSnoozeFor(42, 10), want: ReminderAction{Kind: "sd", MsgID: 42, Arg: 10}},
		{
			name: "snooze thirty",
			data: CBReminderSnoozeFor(42, 30),
			want: ReminderAction{Kind: "sd", MsgID: 42, Arg: 30},
		},
		{name: "snooze hour", data: CBReminderSnoozeFor(42, 60), want: ReminderAction{Kind: "sd", MsgID: 42, Arg: 60}},
		{name: "back", data: CBReminderBack(42), want: ReminderAction{Kind: "bk", MsgID: 42}},
		{name: "max ids", data: CBReminderOK(math.MaxInt64, math.MaxInt64), want: ReminderAction{
			Kind: "ok", MsgID: math.MaxInt64, Arg: math.MaxInt64,
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseReminder(tt.data)
			if err != nil {
				t.Fatalf("ParseReminder(%q) error = %v", tt.data, err)
			}

			if got != tt.want {
				t.Errorf("ParseReminder(%q) = %+v, want %+v", tt.data, got, tt.want)
			}
		})
	}
}

func TestParseReminderRejects(t *testing.T) {
	tests := []string{
		"",
		"rm:",
		"rm:ok:1",
		"rm:ok:1:2:3",
		"rm:ok:x:1",
		"rm:ok:1:x",
		"rm:sd:1:99",
		"rm:sd:1",
		"rm:sd:x:10",
		"rm:sd:1:10:2",
		"rm:all",
		"rm:all:1:2",
		"rm:unknown:1",
		"md:v:1",
		"ob:tz:Europe/Moscow",
		"xx:ok:1:2",
	}

	for _, data := range tests {
		t.Run(data, func(t *testing.T) {
			if _, err := ParseReminder(data); !errors.Is(err, ErrBadCallback) {
				t.Errorf("ParseReminder(%q) error = %v, want ErrBadCallback", data, err)
			}
		})
	}
}
