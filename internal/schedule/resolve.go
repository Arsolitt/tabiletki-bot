package schedule

import (
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
)

const probeSpan = 24 * time.Hour

// ResolveLocalDateTime probes the zone offsets itself: time.Date resolves a nonexistent wall time
// to an instant one gap earlier and a repeated one to the second occurrence.
func ResolveLocalDateTime(date domain.LocalDate, clock domain.LocalTime, loc *time.Location) time.Time {
	wall := time.Date(date.Year, date.Month, date.Day, clock.Hour, clock.Minute, 0, 0, time.UTC)
	oldOffset := zoneOffset(loc, wall.Add(-probeSpan))
	newOffset := zoneOffset(loc, wall.Add(probeSpan))

	if oldOffset == newOffset {
		return wall.Add(-offsetDuration(oldOffset))
	}

	if newOffset > oldOffset {
		return resolveGap(wall, date, clock, loc, newOffset, newOffset-oldOffset)
	}

	return resolveFold(wall, date, clock, loc, oldOffset, newOffset)
}

func resolveGap(
	wall time.Time,
	date domain.LocalDate,
	clock domain.LocalTime,
	loc *time.Location,
	postOffset, gapSeconds int,
) time.Time {
	candidate := wall.Add(-offsetDuration(postOffset))
	if sameWall(candidate, date, clock, loc) {
		return candidate
	}

	return candidate.Add(offsetDuration(gapSeconds))
}

func resolveFold(
	wall time.Time,
	date domain.LocalDate,
	clock domain.LocalTime,
	loc *time.Location,
	oldOffset, newOffset int,
) time.Time {
	first := wall.Add(-offsetDuration(oldOffset))
	if sameWall(first, date, clock, loc) {
		return first
	}

	return wall.Add(-offsetDuration(newOffset))
}

func zoneOffset(loc *time.Location, instant time.Time) int {
	_, offset := instant.In(loc).Zone()

	return offset
}

func offsetDuration(seconds int) time.Duration {
	return time.Duration(seconds) * time.Second
}

func sameWall(t time.Time, date domain.LocalDate, clock domain.LocalTime, loc *time.Location) bool {
	local := t.In(loc)

	return local.Year() == date.Year &&
		local.Month() == date.Month &&
		local.Day() == date.Day &&
		local.Hour() == clock.Hour &&
		local.Minute() == clock.Minute
}
