package ipc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/duxlabs-dev/dux-calendar/core/ent/account"
	"github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
	"github.com/duxlabs-dev/dux-calendar/core/internal/mocks"
	"github.com/duxlabs-dev/dux-calendar/core/internal/recurrence"
	"github.com/duxlabs-dev/dux-calendar/core/repo"
)

func TestEventCreateRequiresEventCalendar(t *testing.T) {
	for _, tc := range []struct {
		name       string
		components []string
		wantErr    string
	}{
		{"task list", []string{calendar.ComponentVTodo}, "holds tasks, not events"},
		{"events and tasks", []string{calendar.ComponentVEvent, calendar.ComponentVTodo}, ""},
		{"undeclared components", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newIcsFixture(t, account.KindGoogle, false)
			_, err := f.repo.UpsertCalendar(context.Background(), repo.UpsertCalendarInput{
				ID: "target", AccountID: "acc", RemoteID: "target", Name: "Target", SupportedComponents: tc.components,
			})
			require.NoError(t, err)

			provider := mocks.NewMockProvider(t)
			provider.EXPECT().Close().Return(nil).Maybe()
			provider.EXPECT().CreateEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, cal calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
					if !cal.HoldsEvents() {
						return nil, errors.New("googleapi: Error 404: Not Found, notFound")
					}
					created := *ev
					created.UID = "created"
					return &created, nil
				}).Maybe()
			f.register(t, calendar.AccountGoogle, provider)

			out := routeAndRead(t, Request{ID: 1, Method: "events.create", Params: map[string]any{
				"calendarId": "target", "summary": "Planning",
				"start": "2026-09-10T12:00:00Z", "end": "2026-09-10T13:00:00Z",
			}}, f.deps)

			if tc.wantErr != "" {
				assert.Contains(t, out["error"], tc.wantErr)
				return
			}
			assert.Equal(t, "Planning", resultOf(t, out)["summary"])
		})
	}
}

func TestEventFromParamsRecurrence(t *testing.T) {
	base := calendar.Event{
		Summary: "standup",
		Start:   time.Date(2026, 7, 6, 9, 0, 0, 0, time.UTC),
		End:     time.Date(2026, 7, 6, 9, 30, 0, 0, time.UTC),
	}

	t.Run("sets rrule from list", func(t *testing.T) {
		ev, err := eventFromParams(base, map[string]any{"recurrence": []any{"FREQ=WEEKLY;BYDAY=MO,WE"}})
		require.NoError(t, err)
		require.NotNil(t, ev.Recurrence)
		assert.Equal(t, []string{"FREQ=WEEKLY;BYDAY=MO,WE"}, ev.Recurrence.RRule)
	})

	t.Run("empty list clears recurrence", func(t *testing.T) {
		withRule := base
		withRule.Recurrence = &calendar.Recurrence{RRule: []string{"FREQ=DAILY"}}
		ev, err := eventFromParams(withRule, map[string]any{"recurrence": []any{}})
		require.NoError(t, err)
		assert.Nil(t, ev.Recurrence)
	})

	t.Run("replacing rrule preserves rdate and exdate", func(t *testing.T) {
		withRule := base
		withRule.Recurrence = &calendar.Recurrence{
			RRule:  []string{"FREQ=DAILY"},
			RDate:  []string{"20260710T090000Z"},
			ExDate: []string{"20260708T090000Z"},
		}
		ev, err := eventFromParams(withRule, map[string]any{"recurrence": []any{"FREQ=WEEKLY"}})
		require.NoError(t, err)
		require.NotNil(t, ev.Recurrence)
		assert.Equal(t, []string{"FREQ=WEEKLY"}, ev.Recurrence.RRule)
		assert.Equal(t, []string{"20260710T090000Z"}, ev.Recurrence.RDate)
		assert.Equal(t, []string{"20260708T090000Z"}, ev.Recurrence.ExDate)
	})

	t.Run("absent key leaves recurrence untouched", func(t *testing.T) {
		withRule := base
		withRule.Recurrence = &calendar.Recurrence{RRule: []string{"FREQ=DAILY"}}
		ev, err := eventFromParams(withRule, map[string]any{"summary": "renamed"})
		require.NoError(t, err)
		require.NotNil(t, ev.Recurrence)
		assert.Equal(t, []string{"FREQ=DAILY"}, ev.Recurrence.RRule)
	})
}

func TestShiftSeriesTimes(t *testing.T) {
	masterStart := time.Date(2026, 7, 6, 14, 0, 0, 0, time.UTC)
	occStart := time.Date(2026, 7, 20, 14, 0, 0, 0, time.UTC)

	t.Run("unchanged occurrence times keep the master start", func(t *testing.T) {
		ev := shiftSeriesTimes(calendar.Event{
			Start: occStart,
			End:   occStart.Add(time.Hour),
		}, masterStart, occStart)
		assert.Equal(t, masterStart, ev.Start)
		assert.Equal(t, masterStart.Add(time.Hour), ev.End)
	})

	t.Run("moved occurrence shifts the series by the delta", func(t *testing.T) {
		ev := shiftSeriesTimes(calendar.Event{
			Start: occStart.Add(90 * time.Minute),
			End:   occStart.Add(90*time.Minute + 2*time.Hour),
		}, masterStart, occStart)
		assert.Equal(t, masterStart.Add(90*time.Minute), ev.Start)
		assert.Equal(t, masterStart.Add(90*time.Minute+2*time.Hour), ev.End)
	})
}

func TestExDateValue(t *testing.T) {
	occ := time.Date(2026, 7, 23, 19, 0, 0, 0, time.UTC)

	t.Run("timed uses UTC date-time form", func(t *testing.T) {
		assert.Equal(t, "20260723T190000Z", exDateValue(occ, false))
	})

	t.Run("zoned instant normalizes to UTC", func(t *testing.T) {
		ny, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)
		assert.Equal(t, "20260723T190000Z", exDateValue(occ.In(ny), false))
	})

	t.Run("all day uses date form", func(t *testing.T) {
		assert.Equal(t, "20260723", exDateValue(occ, true))
	})
}

// The exclusion written by deleteEventOccurrence must suppress exactly that
// occurrence when the series expands again.
func TestExDateValueExcludesOccurrence(t *testing.T) {
	series := recurrence.Series{
		Start: time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC),
		RRule: []string{"FREQ=DAILY"},
	}
	from := series.Start
	to := series.Start.AddDate(0, 0, 4)

	starts, err := recurrence.Expand(series, from, to)
	require.NoError(t, err)
	require.Len(t, starts, 5)

	series.ExDate = []string{exDateValue(starts[2], false)}
	starts, err = recurrence.Expand(series, from, to)
	require.NoError(t, err)
	require.Len(t, starts, 4)
	for _, s := range starts {
		assert.NotEqual(t, time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC), s.UTC())
	}
}

func TestEventFromParamsAllDayKeepsWrittenDate(t *testing.T) {
	ev, err := eventFromParams(calendar.Event{}, map[string]any{
		"summary": "holiday",
		"allDay":  true,
		"start":   "2026-08-01T00:00:00+02:00",
		"end":     "2026-08-02T00:00:00+02:00",
	})
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), ev.Start)
	assert.Equal(t, time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC), ev.End)

	timed, err := eventFromParams(calendar.Event{}, map[string]any{
		"summary": "call",
		"start":   "2026-08-01T09:00:00+02:00",
		"end":     "2026-08-01T09:30:00+02:00",
	})
	require.NoError(t, err)
	assert.True(t, timed.Start.Equal(time.Date(2026, 8, 1, 7, 0, 0, 0, time.UTC)))
}

func TestParseOccurrenceStart(t *testing.T) {
	allDay, err := parseOccurrenceStart("2026-08-01T00:00:00-05:00", true)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), allDay)

	timed, err := parseOccurrenceStart("2026-08-01T09:00:00-05:00", false)
	require.NoError(t, err)
	assert.True(t, timed.Equal(time.Date(2026, 8, 1, 14, 0, 0, 0, time.UTC)))

	_, err = parseOccurrenceStart("yesterday", false)
	require.Error(t, err)
}

func TestEventFromParamsTransparency(t *testing.T) {
	base := calendar.Event{
		Summary: "focus time",
		Start:   time.Date(2026, 7, 6, 9, 0, 0, 0, time.UTC),
		End:     time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC),
	}

	for raw, want := range map[string]string{"transparent": "transparent", "free": "transparent", "OPAQUE": "opaque", "busy": "opaque"} {
		ev, err := eventFromParams(base, map[string]any{"transparency": raw})
		require.NoError(t, err, raw)
		assert.Equal(t, want, ev.Transparency, raw)
	}

	t.Run("absent leaves the field alone", func(t *testing.T) {
		base.Transparency = "transparent"
		ev, err := eventFromParams(base, map[string]any{"summary": "renamed"})
		require.NoError(t, err)
		assert.Equal(t, "transparent", ev.Transparency)
	})

	t.Run("empty unsets it", func(t *testing.T) {
		base.Transparency = "transparent"
		ev, err := eventFromParams(base, map[string]any{"transparency": ""})
		require.NoError(t, err)
		assert.Equal(t, "", ev.Transparency)
	})

	t.Run("other values are refused", func(t *testing.T) {
		_, err := eventFromParams(base, map[string]any{"transparency": "maybe"})
		require.Error(t, err)
	})
}
