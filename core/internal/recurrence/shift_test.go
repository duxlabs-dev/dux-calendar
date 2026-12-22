package recurrence

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShiftValues(t *testing.T) {
	hour := time.Hour

	t.Run("utc date-time keeps the trailing z", func(t *testing.T) {
		assert.Equal(t, []string{"20260715T100000Z"}, ShiftValues([]string{"20260715T090000Z"}, hour, time.UTC))
	})

	t.Run("date-only stays a date", func(t *testing.T) {
		assert.Equal(t, []string{"20260716"}, ShiftValues([]string{"20260715"}, 24*hour, time.UTC))
	})

	t.Run("comma list moves every value", func(t *testing.T) {
		assert.Equal(t, []string{"20260715T080000Z,20260722T080000Z"},
			ShiftValues([]string{"20260715T090000Z,20260722T090000Z"}, -hour, time.UTC))
	})

	t.Run("floating value keeps the local form", func(t *testing.T) {
		ny, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)
		assert.Equal(t, []string{"20260715T100000"}, ShiftValues([]string{"20260715T090000"}, hour, ny))
	})

	t.Run("empty stays nil", func(t *testing.T) {
		assert.Nil(t, ShiftValues(nil, hour, time.UTC))
	})

	t.Run("zero delta returns the same values", func(t *testing.T) {
		assert.Equal(t, []string{"20260715T090000Z"}, ShiftValues([]string{"20260715T090000Z"}, 0, time.UTC))
	})
}

func TestShiftRule(t *testing.T) {
	hour := time.Hour

	t.Run("until moves and the rest of the rule is untouched", func(t *testing.T) {
		assert.Equal(t, "FREQ=WEEKLY;BYDAY=MO;UNTIL=20260731T100000Z",
			ShiftRule("FREQ=WEEKLY;BYDAY=MO;UNTIL=20260731T090000Z", hour, time.UTC))
	})

	t.Run("date-only until moves by whole days", func(t *testing.T) {
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260801", ShiftRule("FREQ=DAILY;UNTIL=20260731", 24*hour, time.UTC))
	})

	t.Run("rule without until is unchanged", func(t *testing.T) {
		const rule = "FREQ=WEEKLY;COUNT=5;BYDAY=MO"
		assert.Equal(t, rule, ShiftRule(rule, hour, time.UTC))
	})

	t.Run("zero delta leaves the rule unchanged", func(t *testing.T) {
		const rule = "FREQ=WEEKLY;UNTIL=20260731T090000Z"
		assert.Equal(t, rule, ShiftRule(rule, 0, time.UTC))
	})
}

func TestLocation(t *testing.T) {
	start := time.Date(2026, 7, 15, 9, 0, 0, 0, time.UTC)

	t.Run("all-day resolves to utc", func(t *testing.T) {
		assert.Equal(t, time.UTC, Location(true, "America/New_York", start))
	})

	t.Run("named zone wins over the start", func(t *testing.T) {
		assert.Equal(t, "America/New_York", Location(false, "America/New_York", start).String())
	})

	t.Run("unknown zone falls back to the start", func(t *testing.T) {
		offset := time.FixedZone("OFF", 3600)
		assert.Equal(t, "OFF", Location(false, "Not/AZone", start.In(offset)).String())
	})

	t.Run("empty zone uses the start", func(t *testing.T) {
		offset := time.FixedZone("OFF", 3600)
		assert.Equal(t, "OFF", Location(false, "", start.In(offset)).String())
	})
}
