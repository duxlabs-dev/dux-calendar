package ipc

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/duxlabs-dev/dux-calendar/core/ent/account"
	"github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
	"github.com/duxlabs-dev/dux-calendar/core/internal/mocks"
	"github.com/duxlabs-dev/dux-calendar/core/repo"
)

func TestEventUpdateOccurrenceScopeWritesOverride(t *testing.T) {
	f := newIcsFixture(t, account.KindLocal, false)
	ctx := context.Background()

	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	master, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal",
		UID:        "weekly",
		Summary:    "Weekly",
		Start:      masterStart,
		End:        masterStart.Add(time.Hour),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY"}},
	})
	require.NoError(t, err)

	occurrence := masterStart.AddDate(0, 0, 7)
	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil)
	provider.EXPECT().Kind().Return(calendar.AccountLocal)

	var updated calendar.Event
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			updated = *ev
			return ev, nil
		})
	f.register(t, calendar.AccountLocal, provider)

	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.update", Params: map[string]any{
		"id":              master.ID,
		"scope":           "occurrence",
		"summary":         "Weekly (moved)",
		"start":           occurrence.Add(2 * time.Hour).Format(time.RFC3339),
		"end":             occurrence.Add(3 * time.Hour).Format(time.RFC3339),
		"allDay":          false,
		"occurrenceStart": occurrence.Format(time.RFC3339),
	}}, f.deps))

	assert.Equal(t, "Weekly (moved)", updated.Summary)
	assert.Equal(t, "weekly", updated.RecurringID)
	assert.True(t, updated.OriginalStart.Equal(occurrence))
	assert.Equal(t, "weekly/20260608T090000Z", updated.UID)
	assert.Nil(t, updated.Recurrence)
	assert.True(t, updated.Start.Equal(occurrence.Add(2*time.Hour)))
	assert.True(t, updated.End.Equal(occurrence.Add(3*time.Hour)))

	stored, err := f.repo.GetEventByUID(ctx, updated.UID, "cal")
	require.NoError(t, err)
	assert.Equal(t, "weekly", stored.RecurringID)
	require.NotNil(t, stored.OriginalStart)
	assert.True(t, stored.OriginalStart.Equal(occurrence))
}

func TestEventUpdateSeriesRebasesOverrideSlots(t *testing.T) {
	f := newIcsFixture(t, account.KindLocal, false)
	ctx := context.Background()

	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	master, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal",
		UID:        "weekly",
		Summary:    "Weekly",
		Start:      masterStart,
		End:        masterStart.Add(time.Hour),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY"}},
	})
	require.NoError(t, err)

	occurrence := masterStart.AddDate(0, 0, 7)
	moved := occurrence.Add(5 * time.Hour)
	override, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID:    "cal",
		UID:           "weekly/20260608T090000Z",
		Summary:       "Weekly (moved)",
		Start:         moved,
		End:           moved.Add(time.Hour),
		RecurringID:   "weekly",
		OriginalStart: occurrence,
	})
	require.NoError(t, err)

	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil)
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			return ev, nil
		})
	f.register(t, calendar.AccountLocal, provider)

	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.update", Params: map[string]any{
		"id":      master.ID,
		"scope":   "series",
		"summary": "Weekly (new time)",
		"start":   masterStart.Add(6 * time.Hour).Format(time.RFC3339),
		"end":     masterStart.Add(7 * time.Hour).Format(time.RFC3339),
		"allDay":  false,
	}}, f.deps))

	stored, err := f.repo.GetEvent(ctx, override.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.OriginalStart)
	assert.True(t, stored.OriginalStart.Equal(occurrence.Add(6*time.Hour)))
	assert.True(t, stored.Start.Equal(moved))

	from := masterStart.Add(-24 * time.Hour)
	to := masterStart.AddDate(0, 0, 22)
	events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
		Filter: repo.EventFilter{From: &from, To: &to, IncludeRecurring: true},
	})
	require.NoError(t, err)
	require.Len(t, events, 4)

	var movedCount int
	for _, ev := range events {
		if ev.Summary == "Weekly (moved)" {
			movedCount++
			assert.Equal(t, 14, ev.Start.Hour())
			continue
		}
		require.Equal(t, "Weekly (new time)", ev.Summary)
		assert.Equal(t, 15, ev.Start.Hour())
	}
	assert.Equal(t, 1, movedCount)
}

// overrideProvider adds the override capabilities to the mock and records the
// order they run in. The fixed mapping mirrors icalconv.RebaseEventOverrides.
type overrideProvider struct {
	*mocks.MockProvider
	calls   []string
	removed []calendar.Event
	mapping map[string]string
}

func (p *overrideProvider) RemoveEventOccurrence(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
	p.calls = append(p.calls, "remove")
	p.removed = append(p.removed, ev)
	return nil
}

func (p *overrideProvider) RebaseEventOccurrences(_ context.Context, _ calendar.Calendar, _ calendar.Event, _ time.Duration) (map[string]string, error) {
	p.calls = append(p.calls, "rebase")
	return p.mapping, nil
}

func TestEventUpdateSeriesFromExceptionCollapsesOverride(t *testing.T) {
	f := newIcsFixture(t, account.KindLocal, false)
	ctx := context.Background()

	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	_, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal",
		UID:        "weekly",
		Summary:    "Weekly",
		Start:      masterStart,
		End:        masterStart.Add(time.Hour),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY"}},
	})
	require.NoError(t, err)

	seedOverride := func(uid, summary string, slot, start time.Time) string {
		row, upsertErr := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
			CalendarID:    "cal",
			UID:           uid,
			Summary:       summary,
			Start:         start,
			End:           start.Add(time.Hour),
			RecurringID:   "weekly",
			OriginalStart: slot,
		})
		require.NoError(t, upsertErr)
		return row.ID
	}

	editedSlot := masterStart.AddDate(0, 0, 7)
	editedStart := editedSlot.Add(2 * time.Hour)
	editedID := seedOverride("weekly/20260608T090000Z", "Weekly (edited)", editedSlot, editedStart)

	otherSlot := masterStart.AddDate(0, 0, 14)
	otherStart := otherSlot.Add(5 * time.Hour)
	seedOverride("weekly/20260615T090000Z", "Weekly (other)", otherSlot, otherStart)

	provider := mocks.NewMockProvider(t)
	overrides := &overrideProvider{
		MockProvider: provider,
		mapping: map[string]string{
			"weekly/20260615T090000Z": "weekly/20260615T120000Z",
		},
	}
	provider.EXPECT().Close().Return(nil)
	provider.EXPECT().Kind().Return(calendar.AccountLocal)
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			return ev, nil
		})
	f.register(t, calendar.AccountLocal, overrides)

	requestedStart := editedStart.Add(time.Hour)
	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.update", Params: map[string]any{
		"id":      editedID,
		"scope":   "series",
		"summary": "Weekly (renamed)",
		"start":   requestedStart.Format(time.RFC3339),
		"end":     requestedStart.Add(time.Hour).Format(time.RFC3339),
		"allDay":  false,
	}}, f.deps))

	require.Len(t, overrides.removed, 1, "the series edit takes over the override")
	assert.Equal(t, "weekly", overrides.removed[0].RecurringID)
	assert.True(t, overrides.removed[0].OriginalStart.Equal(editedSlot))
	assert.Equal(t, []string{"remove", "rebase"}, overrides.calls, "the override must be gone before the rebase moves its occurrence key")

	_, err = f.repo.GetEvent(ctx, editedID)
	assert.Error(t, err, "the occurrence renders from the master again")

	storedMaster, err := f.repo.GetEventByUID(ctx, "weekly", "cal")
	require.NoError(t, err)
	assert.Equal(t, "Weekly (renamed)", storedMaster.Summary)
	assert.True(t, storedMaster.Start.Equal(masterStart.Add(3*time.Hour)), "the series takes the caller's new start")

	storedOther, err := f.repo.GetEventByUID(ctx, "weekly/20260615T120000Z", "cal")
	require.NoError(t, err)
	assert.Equal(t, "Weekly (other)", storedOther.Summary)
	require.NotNil(t, storedOther.OriginalStart)
	assert.True(t, storedOther.OriginalStart.Equal(otherSlot.Add(3*time.Hour)))
	assert.True(t, storedOther.Start.Equal(otherStart), "the other exception keeps its own start")

	from := masterStart.Add(-24 * time.Hour)
	to := masterStart.AddDate(0, 0, 22)
	events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
		Filter: repo.EventFilter{From: &from, To: &to, IncludeRecurring: true},
	})
	require.NoError(t, err)
	require.Len(t, events, 4, "one occurrence per week, the other exception kept its own start")

	hours := make([]int, 0, len(events))
	for _, ev := range events {
		hours = append(hours, ev.Start.Hour())
	}
	assert.Equal(t, []int{12, 12, 14, 12}, hours)
}

func TestEventMoveKeepsDeletedOccurrenceGone(t *testing.T) {
	f := newIcsFixture(t, account.KindLocal, false)
	ctx := context.Background()

	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	master, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal",
		UID:        "weekly",
		Summary:    "Weekly",
		Start:      masterStart,
		End:        masterStart.Add(time.Hour),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY"}},
	})
	require.NoError(t, err)

	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil).Twice()
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			return ev, nil
		}).Twice()
	f.register(t, calendar.AccountLocal, provider)

	deleted := masterStart.AddDate(0, 0, 7)
	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
		"id":              master.ID,
		"occurrenceStart": deleted.Format(time.RFC3339),
	}}, f.deps))

	resultOf(t, routeAndRead(t, Request{ID: 2, Method: "events.update", Params: map[string]any{
		"id":      master.ID,
		"scope":   "series",
		"summary": "Weekly",
		"start":   masterStart.Add(time.Hour).Format(time.RFC3339),
		"end":     masterStart.Add(2 * time.Hour).Format(time.RFC3339),
		"allDay":  false,
	}}, f.deps))

	from := masterStart.Add(-time.Hour)
	to := masterStart.AddDate(0, 0, 15)
	events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
		Filter: repo.EventFilter{From: &from, To: &to, IncludeRecurring: true},
	})
	require.NoError(t, err)
	require.Len(t, events, 2, "June 1 and June 15 remain, June 8 stays deleted")
	for _, ev := range events {
		assert.False(t, ev.Start.Equal(deleted), "the deleted occurrence must stay gone")
		assert.False(t, ev.Start.Equal(deleted.Add(time.Hour)), "the deleted occurrence must not come back at the moved time")
		assert.Equal(t, 10, ev.Start.Hour())
	}
}

func TestEventMoveKeepsBoundedSeriesLength(t *testing.T) {
	f := newIcsFixture(t, account.KindLocal, false)
	ctx := context.Background()

	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	master, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal",
		UID:        "weekly",
		Summary:    "Weekly",
		Start:      masterStart,
		End:        masterStart.Add(time.Hour),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY;UNTIL=20260615T090000Z"}},
	})
	require.NoError(t, err)

	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil).Twice()
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			return ev, nil
		}).Twice()
	f.register(t, calendar.AccountLocal, provider)

	deleted := masterStart.AddDate(0, 0, 7)
	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
		"id":              master.ID,
		"occurrenceStart": deleted.Format(time.RFC3339),
	}}, f.deps))

	resultOf(t, routeAndRead(t, Request{ID: 2, Method: "events.update", Params: map[string]any{
		"id":      master.ID,
		"scope":   "series",
		"summary": "Weekly",
		"start":   masterStart.Add(time.Hour).Format(time.RFC3339),
		"end":     masterStart.Add(2 * time.Hour).Format(time.RFC3339),
		"allDay":  false,
	}}, f.deps))

	stored, err := f.repo.GetEventByUID(ctx, "weekly", "cal")
	require.NoError(t, err)
	rule := calendar.RecurrenceFromMap(stored.Recurrence)
	require.NotNil(t, rule)
	require.Len(t, rule.RRule, 1)
	assert.Equal(t, "FREQ=WEEKLY;UNTIL=20260615T100000Z", rule.RRule[0])
	assert.Equal(t, []string{"20260608T100000Z"}, rule.ExDate)

	from := masterStart.Add(-time.Hour)
	to := masterStart.AddDate(0, 0, 15)
	events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
		Filter: repo.EventFilter{From: &from, To: &to, IncludeRecurring: true},
	})
	require.NoError(t, err)
	require.Len(t, events, 2, "a bounded series keeps its occurrence count after the move")
}
