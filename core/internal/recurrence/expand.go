package recurrence

import (
	"errors"
	"strings"
	"time"

	"github.com/duxlabs-dev/dux-calendar/core/internal/tzcache"
	"github.com/teambition/rrule-go"
)

type Series struct {
	Start    time.Time
	AllDay   bool
	TimeZone string
	RRule    []string
	RDate    []string
	ExDate   []string
}

var ErrNoRule = errors.New("recurrence: series has no rrule or rdate")

// Expand returns occurrence start times within [from, to], inclusive.
func Expand(s Series, from, to time.Time) ([]time.Time, error) {
	if len(s.RRule) == 0 && len(s.RDate) == 0 {
		return nil, ErrNoRule
	}

	loc := s.location()
	dtstart := s.Start.In(loc)

	set := rrule.Set{}
	set.DTStart(dtstart)

	ruleCount := 0
	for _, line := range s.RRule {
		opt, err := rrule.StrToROptionInLocation(line, loc)
		if err != nil {
			continue
		}
		opt.Dtstart = dtstart
		defaultYearlyMonth(opt, dtstart)
		// rrule-go caps unbounded rules at dtstart + ~292 years (1<<63-1 ns), so
		// series starting far in the past (Evolution's year-1604 birthday
		// placeholder) would never reach the window. Bounding at the window end
		// is invisible to results within [from, to].
		if opt.Until.IsZero() {
			opt.Until = to.In(loc)
		}
		rule, err := rrule.NewRRule(*opt)
		if err != nil {
			continue
		}
		set.RRule(rule)
		ruleCount++
	}

	for _, t := range parseDates(s.RDate, loc) {
		set.RDate(t)
		ruleCount++
	}
	if ruleCount == 0 {
		return nil, ErrNoRule
	}

	for _, t := range parseDates(s.ExDate, loc) {
		set.ExDate(t)
	}

	return set.Between(from, to, true), nil
}

func (s Series) location() *time.Location {
	return Location(s.AllDay, s.TimeZone, s.Start)
}

// Location resolves the zone a series is evaluated in: UTC for an all-day
// series, the named zone when it loads, otherwise the start's own zone.
func Location(allDay bool, tzid string, start time.Time) *time.Location {
	switch {
	case allDay:
		return time.UTC
	case tzid != "":
		if loc, err := tzcache.Load(tzid); err == nil {
			return loc
		}
	}
	return start.Location()
}

// parseDates handles RDATE/EXDATE property values: comma-separated lists of
// date, local date-time, or UTC date-time forms.
func parseDates(values []string, loc *time.Location) []time.Time {
	var out []time.Time
	for _, value := range values {
		for raw := range strings.SplitSeq(value, ",") {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			t, err := ParseDateTime(raw, loc)
			if err != nil {
				continue
			}
			out = append(out, t)
		}
	}
	return out
}

// ParseDateTime parses an iCalendar date or date-time property value,
// interpreting floating local times in loc.
func ParseDateTime(raw string, loc *time.Location) (time.Time, error) {
	switch {
	case strings.HasSuffix(raw, "Z"):
		return time.ParseInLocation("20060102T150405Z", raw, time.UTC)
	case len(raw) == 8:
		return time.ParseInLocation("20060102", raw, loc)
	default:
		return time.ParseInLocation("20060102T150405", raw, loc)
	}
}

// defaultYearlyMonth fills in BYMONTH from dtstart when FREQ=YEARLY specifies
// BYMONTHDAY without BYMONTH (or other year/week/weekday filters). rrule-go
// only defaults BYMONTH when BYMONTHDAY is empty, which would otherwise expand
// onto every month of the year.
func defaultYearlyMonth(opt *rrule.ROption, dtstart time.Time) {
	if opt.Freq == rrule.YEARLY &&
		len(opt.Bymonth) == 0 &&
		len(opt.Bymonthday) > 0 &&
		len(opt.Byweekno) == 0 &&
		len(opt.Byyearday) == 0 &&
		len(opt.Byweekday) == 0 &&
		len(opt.Byeaster) == 0 {
		opt.Bymonth = []int{int(dtstart.Month())}
	}
}
