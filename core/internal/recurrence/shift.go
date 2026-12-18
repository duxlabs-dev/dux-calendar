package recurrence

import (
	"strings"
	"time"
)

// ShiftValues moves every occurrence-keyed value by delta, keeping the DATE or
// date-time form of each value so a date does not gain a time.
func ShiftValues(values []string, delta time.Duration, loc *time.Location) []string {
	if len(values) == 0 || delta == 0 {
		return values
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		parts := strings.Split(value, ",")
		for i, raw := range parts {
			parts[i] = shiftValue(strings.TrimSpace(raw), delta, loc)
		}
		out = append(out, strings.Join(parts, ","))
	}
	return out
}

// ShiftRule moves the UNTIL of an RRULE by delta and returns the line otherwise
// unchanged.
func ShiftRule(rule string, delta time.Duration, loc *time.Location) string {
	if delta == 0 {
		return rule
	}

	parts := strings.Split(rule, ";")
	for i, part := range parts {
		name, value, ok := strings.Cut(part, "=")
		if !ok || !strings.EqualFold(name, "UNTIL") {
			continue
		}
		parts[i] = name + "=" + shiftValue(value, delta, loc)
	}
	return strings.Join(parts, ";")
}

// shiftValue keeps the form it was given: a DATE stays a DATE, a UTC date-time
// keeps its Z, and a floating date-time stays local.
func shiftValue(raw string, delta time.Duration, loc *time.Location) string {
	moved, err := ParseDateTime(raw, loc)
	if err != nil {
		return raw
	}
	moved = moved.Add(delta)
	switch {
	case len(raw) == 8:
		return moved.Format("20060102")
	case strings.HasSuffix(raw, "Z"):
		return moved.UTC().Format("20060102T150405") + "Z"
	default:
		return moved.In(loc).Format("20060102T150405")
	}
}
