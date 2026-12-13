package ipc

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/duxlabs-dev/dux-calendar/core/ent"
	"github.com/duxlabs-dev/dux-calendar/core/ent/account"
	"github.com/duxlabs-dev/dux-calendar/core/ent/event"
	"github.com/duxlabs-dev/dux-calendar/core/internal/calendar"
	"github.com/duxlabs-dev/dux-calendar/core/internal/mocks"
	"github.com/duxlabs-dev/dux-calendar/core/repo"
)

// removerProvider adds OccurrenceRemover to the provider mock.
type removerProvider struct {
	*mocks.MockProvider
	removed []calendar.Event
}

func (p *removerProvider) RemoveEventOccurrence(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
	p.removed = append(p.removed, ev)
	return nil
}

type exceptionSeries struct {
	master *ent.Event
	target *ent.Event
	other  *ent.Event
	occ    time.Time
}

func seedExceptionSeries(t *testing.T, f icsFixture) exceptionSeries {
	t.Helper()
	ctx := context.Background()
	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	master, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "weekly", Summary: "Weekly",
		Start:      masterStart,
		End:        masterStart.Add(time.Hour),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY"}},
	})
	require.NoError(t, err)

	occ := masterStart.AddDate(0, 0, 7)
	target, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "weekly/" + exDateValue(occ, false), RecurringID: "weekly",
		OriginalStart: occ, Summary: "Weekly (moved)",
		Start: occ.Add(2 * time.Hour), End: occ.Add(3 * time.Hour),
	})
	require.NoError(t, err)

	otherOcc := masterStart.AddDate(0, 0, 14)
	other, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "weekly/" + exDateValue(otherOcc, false), RecurringID: "weekly",
		OriginalStart: otherOcc, Summary: "Weekly (other)",
		Start: otherOcc, End: otherOcc.Add(time.Hour),
	})
	require.NoError(t, err)

	return exceptionSeries{master: master, target: target, other: other, occ: occ}
}

func TestEventDeleteExceptionKeepsSeries(t *testing.T) {
	for _, tc := range []struct {
		name        string
		accountKind account.Kind
		calKind     calendar.AccountKind
	}{
		{"local", account.KindLocal, calendar.AccountLocal},
		{"caldav", account.KindCaldav, calendar.AccountCalDAV},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newIcsFixture(t, tc.accountKind, false)
			series := seedExceptionSeries(t, f)

			provider := mocks.NewMockProvider(t)
			remover := &removerProvider{MockProvider: provider}
			provider.EXPECT().Close().Return(nil).Maybe()

			var deleted []calendar.Event
			provider.EXPECT().DeleteEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
					deleted = append(deleted, ev)
					return nil
				}).Maybe()

			var updated calendar.Event
			provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
					updated = *ev
					return ev, nil
				}).Maybe()

			f.register(t, tc.calKind, remover)

			resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
				"id": series.target.ID,
			}}, f.deps))

			require.Len(t, remover.removed, 1, "the override component must be removed")
			assert.Equal(t, series.target.UID, remover.removed[0].UID)
			assert.Equal(t, "weekly", remover.removed[0].RecurringID)
			assert.Empty(t, deleted, "an exception delete must not delete a whole event")

			require.NotNil(t, updated.Recurrence)
			assert.Equal(t, "weekly", updated.UID)
			assert.Contains(t, updated.Recurrence.ExDate, exDateValue(series.occ, false))

			_, err := f.repo.GetEvent(ctx, series.master.ID)
			require.NoError(t, err, "the master must survive")
			_, err = f.repo.GetEvent(ctx, series.other.ID)
			require.NoError(t, err, "other exceptions must survive")
			_, err = f.repo.GetEvent(ctx, series.target.ID)
			assert.Error(t, err, "the deleted exception row must be gone")

			from := series.occ.Add(-time.Hour)
			to := series.occ.Add(24 * time.Hour)
			events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
				Filter: repo.EventFilter{CalendarIDs: []string{"cal"}, From: &from, To: &to, IncludeRecurring: true},
			})
			require.NoError(t, err)
			for _, e := range events {
				assert.False(t, e.Start.UTC().Equal(series.occ), "deleted occurrence must not be expanded again: %s", e.Summary)
			}
		})
	}
}

func TestEventDeleteExceptionIgnoresEditedStart(t *testing.T) {
	ctx := context.Background()
	f := newIcsFixture(t, account.KindLocal, false)
	series := seedExceptionSeries(t, f)

	provider := mocks.NewMockProvider(t)
	remover := &removerProvider{MockProvider: provider}
	provider.EXPECT().Close().Return(nil).Maybe()
	provider.EXPECT().DeleteEvent(mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

	var updated calendar.Event
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			updated = *ev
			return ev, nil
		}).Maybe()
	f.register(t, calendar.AccountLocal, remover)

	editedStart := series.occ.Add(2 * time.Hour)
	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
		"id":              series.target.ID,
		"occurrenceStart": editedStart.Format(time.RFC3339),
	}}, f.deps))

	require.NotNil(t, updated.Recurrence)
	assert.Contains(t, updated.Recurrence.ExDate, exDateValue(series.occ, false))
	assert.NotContains(t, updated.Recurrence.ExDate, exDateValue(editedStart, false))

	_, err := f.repo.GetEvent(ctx, series.master.ID)
	require.NoError(t, err)
}

func TestEventDeleteExceptionNonRemoverCancelsRow(t *testing.T) {
	for _, tc := range []struct {
		name        string
		accountKind account.Kind
		calKind     calendar.AccountKind
	}{
		{"google", account.KindGoogle, calendar.AccountGoogle},
		{"microsoft", account.KindMicrosoft, calendar.AccountMicrosoft},
		{"evolution", account.KindEvolution, calendar.AccountEvolution},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newIcsFixture(t, tc.accountKind, false)
			series := seedExceptionSeries(t, f)

			provider := mocks.NewMockProvider(t)
			provider.EXPECT().Close().Return(nil).Maybe()

			var deleted []calendar.Event
			provider.EXPECT().DeleteEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
					deleted = append(deleted, ev)
					return nil
				}).Once()

			updated := false
			provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
					updated = true
					return ev, nil
				}).Maybe()

			f.register(t, tc.calKind, provider)

			resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
				"id": series.target.ID,
			}}, f.deps))

			require.Len(t, deleted, 1, "the remote instance must be cancelled exactly once")
			assert.Equal(t, series.target.UID, deleted[0].UID)
			assert.False(t, updated, "the non-remover path must not rewrite the master")

			stored, err := f.repo.GetEvent(ctx, series.target.ID)
			require.NoError(t, err, "the cancelled row stays as the suppression marker")
			assert.Equal(t, event.StatusCancelled, stored.Status)
			assert.Equal(t, "weekly", stored.RecurringID)
			require.NotNil(t, stored.OriginalStart)
			assert.True(t, stored.OriginalStart.Equal(series.occ))

			_, err = f.repo.GetEvent(ctx, series.master.ID)
			require.NoError(t, err, "the master must remain")
			_, err = f.repo.GetEvent(ctx, series.other.ID)
			require.NoError(t, err, "other exceptions must remain")

			from := series.occ.Add(-time.Hour)
			to := series.occ.Add(24 * time.Hour)
			events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
				Filter: repo.EventFilter{CalendarIDs: []string{"cal"}, From: &from, To: &to, IncludeRecurring: true},
			})
			require.NoError(t, err)
			for _, e := range events {
				assert.False(t, e.Start.UTC().Equal(series.occ), "the cancelled occurrence must not be expanded: %s", e.Summary)
			}
		})
	}
}

func TestEventDeleteExceptionNonRemoverWithoutMaster(t *testing.T) {
	ctx := context.Background()
	f := newIcsFixture(t, account.KindMicrosoft, false)

	occ := time.Date(2026, 6, 8, 9, 0, 0, 0, time.UTC)
	target, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "missing/" + exDateValue(occ, false), RecurringID: "missing",
		OriginalStart: occ, Summary: "Orphan occurrence",
		Start: occ.Add(time.Hour), End: occ.Add(2 * time.Hour),
	})
	require.NoError(t, err)
	_, err = f.repo.FindEventByUID(ctx, "cal", "missing")
	assert.True(t, repo.IsNotFound(err), "the fixture must not create a master")

	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil).Maybe()

	var deleted []calendar.Event
	provider.EXPECT().DeleteEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
			deleted = append(deleted, ev)
			return nil
		}).Once()

	f.register(t, calendar.AccountMicrosoft, provider)

	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
		"id": target.ID,
	}}, f.deps))

	require.Len(t, deleted, 1, "the remote instance must be cancelled exactly once")
	assert.Equal(t, target.UID, deleted[0].UID)

	stored, err := f.repo.GetEvent(ctx, target.ID)
	require.NoError(t, err, "the row stays as the cancellation marker")
	assert.Equal(t, event.StatusCancelled, stored.Status)
	assert.Equal(t, "missing", stored.RecurringID)

	from := occ.Add(-time.Hour)
	to := occ.Add(24 * time.Hour)
	events, _, err := f.repo.ListEvents(ctx, repo.ListEventsParams{
		Filter: repo.EventFilter{CalendarIDs: []string{"cal"}, From: &from, To: &to, IncludeRecurring: true},
	})
	require.NoError(t, err)
	assert.Empty(t, events, "an orphan occurrence must not be listed")
}

func TestEventDeleteSeriesPromotesOverrides(t *testing.T) {
	for _, tc := range []struct {
		name        string
		accountKind account.Kind
		calKind     calendar.AccountKind
	}{
		{"local", account.KindLocal, calendar.AccountLocal},
		{"caldav", account.KindCaldav, calendar.AccountCalDAV},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newIcsFixture(t, tc.accountKind, false)
			series := seedExceptionSeries(t, f)

			provider := mocks.NewMockProvider(t)
			provider.EXPECT().Close().Return(nil).Maybe()
			provider.EXPECT().Kind().Return(tc.calKind)

			promoted := 0
			provider.EXPECT().CreateEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
					promoted++
					out := *ev
					out.UID = fmt.Sprintf("promoted-%d", promoted)
					return &out, nil
				}).Twice()

			var deleted []calendar.Event
			provider.EXPECT().DeleteEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
					deleted = append(deleted, ev)
					return nil
				}).Once()

			f.register(t, tc.calKind, provider)

			resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
				"id": series.master.ID,
			}}, f.deps))

			require.Equal(t, 2, promoted, "every customised occurrence becomes a standalone event")
			require.Len(t, deleted, 1)
			assert.Equal(t, series.master.UID, deleted[0].UID)

			for _, gone := range []*ent.Event{series.master, series.target, series.other} {
				_, err := f.repo.GetEvent(ctx, gone.ID)
				assert.Error(t, err, "the series rows are gone")
			}

			first, err := f.repo.GetEventByUID(ctx, "promoted-1", "cal")
			require.NoError(t, err)
			assert.Empty(t, first.RecurringID)
			assert.Nil(t, first.OriginalStart)
			assert.Nil(t, first.Recurrence)
			assert.Equal(t, series.target.Summary, first.Summary)
			assert.True(t, first.Start.Equal(series.target.Start))

			second, err := f.repo.GetEventByUID(ctx, "promoted-2", "cal")
			require.NoError(t, err)
			assert.Empty(t, second.RecurringID)
			assert.Nil(t, second.OriginalStart)
			assert.Nil(t, second.Recurrence)
			assert.True(t, second.Start.Equal(series.other.Start))
		})
	}
}

func TestEventDeleteSeriesDropsOverridesOnOtherProviders(t *testing.T) {
	ctx := context.Background()
	f := newIcsFixture(t, account.KindGoogle, false)
	series := seedExceptionSeries(t, f)

	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil).Maybe()
	provider.EXPECT().Kind().Return(calendar.AccountGoogle)

	var deleted []calendar.Event
	provider.EXPECT().DeleteEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev calendar.Event) error {
			deleted = append(deleted, ev)
			return nil
		}).Once()
	f.register(t, calendar.AccountGoogle, provider)

	resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
		"id": series.master.ID,
	}}, f.deps))

	require.Len(t, deleted, 1)
	assert.Equal(t, series.master.UID, deleted[0].UID)
	for _, gone := range []*ent.Event{series.master, series.target, series.other} {
		_, err := f.repo.GetEvent(ctx, gone.ID)
		assert.Error(t, err, "other providers keep the old series delete")
	}
}

func TestEventDeleteExceptionWithoutRecurringMasterMakesNoProviderCall(t *testing.T) {
	ctx := context.Background()
	f := newIcsFixture(t, account.KindLocal, false)

	masterStart := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	master, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "plain", Summary: "Plain",
		Start: masterStart, End: masterStart.Add(time.Hour),
	})
	require.NoError(t, err)

	occ := masterStart.AddDate(0, 0, 7)
	target, err := f.repo.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "plain/" + exDateValue(occ, false), RecurringID: "plain",
		OriginalStart: occ, Summary: "Plain (moved)",
		Start: occ, End: occ.Add(time.Hour),
	})
	require.NoError(t, err)

	provider := mocks.NewMockProvider(t)
	remover := &removerProvider{MockProvider: provider}
	provider.EXPECT().Close().Return(nil).Maybe()
	f.register(t, calendar.AccountLocal, remover)

	out := routeAndRead(t, Request{ID: 1, Method: "events.delete", Params: map[string]any{
		"id": target.ID,
	}}, f.deps)

	errMsg, ok := out["error"].(string)
	require.True(t, ok)
	assert.Contains(t, errMsg, "event is not recurring")

	assert.Empty(t, remover.removed, "the override must not be removed before validation")
	_, err = f.repo.GetEvent(ctx, target.ID)
	require.NoError(t, err, "the exception row must remain")
	_, err = f.repo.GetEvent(ctx, master.ID)
	require.NoError(t, err, "the master must remain")
}
