package tz_test

import (
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
	"unicode"

	"github.com/Arsolitt/tabiletki_bot/internal/tz"
)

const (
	minEntries     = 350
	callbackPrefix = "ob:tzc:"
	callbackLimit  = 64
)

func TestAll(t *testing.T) {
	entries := tz.All()
	if len(entries) < minEntries {
		t.Fatalf("entries = %d, want at least %d", len(entries), minEntries)
	}

	for index, entry := range entries {
		if entry.CityRU == "" || entry.CityEN == "" {
			t.Errorf("%s: empty city name %+v", entry.ZoneID, entry)
		}
		if strings.HasPrefix(entry.ZoneID, "Etc/") {
			t.Errorf("%s: Etc/ zone must not enter the table", entry.ZoneID)
		}
		if _, err := tz.LoadLocation(entry.ZoneID); err != nil {
			t.Errorf("%s: LoadLocation: %v", entry.ZoneID, err)
		}
		if index > 0 && entry.ZoneID <= entries[index-1].ZoneID {
			t.Errorf("%s is not sorted after %s", entry.ZoneID, entries[index-1].ZoneID)
		}
	}
}

func TestPopular(t *testing.T) {
	want := []struct {
		zoneID string
		cityRU string
	}{
		{"Europe/Moscow", "Москва"},
		{"Europe/Kaliningrad", "Калининград"},
		{"Europe/Samara", "Самара"},
		{"Asia/Yekaterinburg", "Екатеринбург"},
		{"Asia/Novosibirsk", "Новосибирск"},
		{"Asia/Vladivostok", "Владивосток"},
		{"Europe/Minsk", "Минск"},
		{"Asia/Almaty", "Алматы"},
	}

	entries := tz.Popular()
	if len(entries) != len(want) {
		t.Fatalf("popular entries = %d, want %d", len(entries), len(want))
	}

	for index, item := range want {
		if entries[index].ZoneID != item.zoneID || entries[index].CityRU != item.cityRU {
			t.Errorf("popular[%d] = %+v, want %s %s", index, entries[index], item.zoneID, item.cityRU)
		}
	}
}

func TestByZoneID(t *testing.T) {
	tests := []struct {
		zoneID string
		cityRU string
		cityEN string
	}{
		{"Europe/Kiev", "Киев", "Kyiv"},
		{"America/New_York", "Нью-Йорк", "New York"},
	}

	for _, test := range tests {
		entry, ok := tz.ByZoneID(test.zoneID)
		if !ok {
			t.Fatalf("%s: not found", test.zoneID)
		}
		if entry.CityRU != test.cityRU || entry.CityEN != test.cityEN {
			t.Errorf("%s = %+v, want %s / %s", test.zoneID, entry, test.cityRU, test.cityEN)
		}
	}

	if _, ok := tz.ByZoneID("Europe/Nowhere"); ok {
		t.Error("Europe/Nowhere found in the table")
	}
}

func TestSearch(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"моск", "Europe/Moscow"},
		{"MOSCOW", "Europe/Moscow"},
		{"екатерин", "Asia/Yekaterinburg"},
		{"Екатеринбург", "Asia/Yekaterinburg"},
		{"  моск  ", "Europe/Moscow"},
	}

	for _, test := range tests {
		entries := tz.Search(test.query, 0)
		if len(entries) == 0 {
			t.Fatalf("Search(%q): no results", test.query)
		}
		if entries[0].ZoneID != test.want {
			t.Errorf("Search(%q)[0] = %s, want %s", test.query, entries[0].ZoneID, test.want)
		}
	}
}

func TestSearchTreatsYoAsYe(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"сева", "Antarctica/Syowa"},
		{"сёва", "Antarctica/Syowa"},
		{"Ёкатеринбург", "Asia/Yekaterinburg"},
	}

	for _, test := range tests {
		entries := tz.Search(test.query, 0)
		if len(entries) == 0 {
			t.Fatalf("Search(%q): no results", test.query)
		}
		if entries[0].ZoneID != test.want {
			t.Errorf("Search(%q)[0] = %s, want %s", test.query, entries[0].ZoneID, test.want)
		}
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	for _, query := range []string{"", "   "} {
		if entries := tz.Search(query, 5); entries != nil {
			t.Errorf("Search(%q) = %v, want nil", query, entries)
		}
	}
}

func TestSearchLimit(t *testing.T) {
	unlimited := tz.Search("а", 0)
	if len(unlimited) <= 3 {
		t.Fatalf("fixture query matches %d entries, want more than 3", len(unlimited))
	}

	limited := tz.Search("а", 3)
	if len(limited) != 3 {
		t.Fatalf("limited results = %d, want 3", len(limited))
	}
	if !slices.Equal(limited, unlimited[:3]) {
		t.Errorf("limited results %v, want the first three of %v", limited, unlimited[:3])
	}
}

func TestLoadLocationRejectsUnknown(t *testing.T) {
	for _, zoneID := range []string{"UTC+3", "Local", "Europe/Nowhere"} {
		if _, err := tz.LoadLocation(zoneID); err == nil {
			t.Errorf("LoadLocation(%q) succeeded, want error", zoneID)
		}
	}
}

func TestFormatLocalClock(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	clock, err := tz.FormatLocalClock("Europe/Moscow", now)
	if err != nil {
		t.Fatalf("FormatLocalClock: %v", err)
	}
	if clock != "13:00" {
		t.Errorf("clock = %s, want 13:00", clock)
	}

	if _, err := tz.FormatLocalClock("Local", now); err == nil {
		t.Error("FormatLocalClock(Local) succeeded, want error")
	}
}

func TestLabel(t *testing.T) {
	tests := []struct {
		name   string
		zoneID string
		now    time.Time
		want   string
	}{
		{
			name:   "hours east",
			zoneID: "Europe/Moscow",
			now:    time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC),
			want:   "Москва (UTC +3)",
		},
		{
			name:   "half hour east",
			zoneID: "Asia/Calcutta",
			now:    time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC),
			want:   "Калькутта (UTC +5:30)",
		},
		{
			name:   "winter west",
			zoneID: "America/New_York",
			now:    time.Date(2026, 1, 12, 12, 0, 0, 0, time.UTC),
			want:   "Нью-Йорк (UTC -5)",
		},
		{
			name:   "summer west",
			zoneID: "America/New_York",
			now:    time.Date(2026, 7, 12, 12, 0, 0, 0, time.UTC),
			want:   "Нью-Йорк (UTC -4)",
		},
		{
			name:   "zero offset",
			zoneID: "Atlantic/Reykjavik",
			now:    time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC),
			want:   "Рейкьявик (UTC +0)",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entry, ok := tz.ByZoneID(test.zoneID)
			if !ok {
				t.Fatalf("%s is missing from the zone table", test.zoneID)
			}

			label, err := tz.Label(entry, test.now)
			if err != nil {
				t.Fatalf("Label(%s): %v", test.zoneID, err)
			}

			if label != test.want {
				t.Errorf("Label(%s) = %q, want %q", test.zoneID, label, test.want)
			}
		})
	}
}

func TestLabelRejectsUnknownZone(t *testing.T) {
	entry := tz.Entry{ZoneID: "Europe/Nowhere", CityRU: "Город"}
	if _, err := tz.Label(entry, time.Now()); err == nil {
		t.Error("Label(Europe/Nowhere) succeeded, want error")
	}
}

func TestCallbackFitsTelegramLimit(t *testing.T) {
	for _, entry := range tz.All() {
		callback := callbackPrefix + entry.ZoneID
		if !isASCII(callback) {
			t.Errorf("%s: callback is not ASCII", callback)
		}
		if len(callback) > callbackLimit {
			t.Errorf("%s: callback is %d bytes, want at most %d", callback, len(callback), callbackLimit)
		}
	}
}

func isASCII(value string) bool {
	for _, symbol := range value {
		if symbol > unicode.MaxASCII {
			return false
		}
	}
	return true
}
