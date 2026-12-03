package eventconv

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duxlabs-dev/dux-calendar/core/ent"
)

func TestFromEntCarriesRecurrence(t *testing.T) {
	origStart := time.Date(2026, 7, 8, 9, 0, 0, 0, time.UTC)
	ev := FromEnt(&ent.Event{
		UID: "abc",
		Recurrence: map[string]any{
			"rrule":  []any{"FREQ=WEEKLY;BYDAY=MO"},
			"exdate": []any{"20260713T090000Z"},
		},
		OriginalStart: &origStart,
	})

	require.NotNil(t, ev.Recurrence)
	assert.Equal(t, []string{"FREQ=WEEKLY;BYDAY=MO"}, ev.Recurrence.RRule)
	assert.Equal(t, []string{"20260713T090000Z"}, ev.Recurrence.ExDate)
	assert.Equal(t, origStart, ev.OriginalStart)
}
