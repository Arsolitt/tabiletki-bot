package tz

//go:generate go run gen.go

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Entry struct {
	ZoneID string
	CityRU string
	CityEN string
}

func All() []Entry {
	return allEntries
}

func Popular() []Entry {
	ids := []string{
		"Europe/Moscow",
		"Europe/Kaliningrad",
		"Europe/Samara",
		"Asia/Yekaterinburg",
		"Asia/Novosibirsk",
		"Asia/Vladivostok",
		"Europe/Minsk",
		"Asia/Almaty",
	}
	zones := make([]Entry, 0, len(ids))
	for _, id := range ids {
		if entry, ok := ByZoneID(id); ok {
			zones = append(zones, entry)
		}
	}
	return zones
}

func ByZoneID(zoneID string) (Entry, bool) {
	index, found := slices.BinarySearchFunc(allEntries, zoneID, func(entry Entry, target string) int {
		return cmp.Compare(entry.ZoneID, target)
	})
	if !found {
		return Entry{}, false
	}
	return allEntries[index], true
}

func Search(query string, limit int) []Entry {
	needle := fold(strings.TrimSpace(query))
	if needle == "" {
		return nil
	}

	var prefix, rest []Entry
	for _, entry := range allEntries {
		if !containsNeedle(entry, needle) {
			continue
		}
		if startsWithNeedle(entry, needle) {
			prefix = append(prefix, entry)
			continue
		}
		rest = append(rest, entry)
	}

	sortEntries(prefix)
	sortEntries(rest)

	entries := slices.Concat(prefix, rest)
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

func LoadLocation(zoneID string) (*time.Location, error) {
	if _, ok := ByZoneID(zoneID); !ok {
		return nil, fmt.Errorf("unknown time zone %q", zoneID)
	}
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return nil, fmt.Errorf("load time zone %q: %w", zoneID, err)
	}
	return location, nil
}

func FormatLocalClock(zoneID string, now time.Time) (string, error) {
	location, err := LoadLocation(zoneID)
	if err != nil {
		return "", err
	}
	return now.In(location).Format("15:04"), nil
}

func fold(value string) string {
	return strings.ReplaceAll(strings.ToLower(value), "ё", "е")
}

func containsNeedle(entry Entry, needle string) bool {
	return strings.Contains(fold(entry.CityRU), needle) ||
		strings.Contains(fold(entry.CityEN), needle) ||
		strings.Contains(fold(entry.ZoneID), needle)
}

func startsWithNeedle(entry Entry, needle string) bool {
	return strings.HasPrefix(fold(entry.CityRU), needle) ||
		strings.HasPrefix(fold(entry.CityEN), needle) ||
		strings.HasPrefix(fold(entry.ZoneID), needle)
}

func sortEntries(entries []Entry) {
	slices.SortFunc(entries, func(a, b Entry) int {
		if order := cmp.Compare(a.CityRU, b.CityRU); order != 0 {
			return order
		}
		return cmp.Compare(a.ZoneID, b.ZoneID)
	})
}
