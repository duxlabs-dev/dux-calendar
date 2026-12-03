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

func TestEventWritesKeepUnsentStoredFields(t *testing.T) {
	organizer := calendar.Attendee{Email: "alice@example.com", Organizer: true}
	guests := []calendar.Attendee{organizer, {Email: "bob@example.com", Status: "accepted"}}
	start := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name   string
		method string
		params map[string]any
	}{
		{"update one field", "events.update", map[string]any{"summary": "Renamed"}},
		{"delete one occurrence", "events.delete", map[string]any{"occurrenceStart": "2026-09-17T12:00:00Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newIcsFixture(t, account.KindGoogle, false)
			stored, err := f.repo.UpsertEvent(context.Background(), repo.UpsertEventInput{
				CalendarID: "cal", UID: "meet-1", RemoteID: "remote-1", Summary: "Weekly",
				Start: start, End: start.Add(time.Hour),
				Recurrence:   map[string]any{"rrule": []any{"FREQ=WEEKLY"}},
				Organizer:    organizer.ToMap(),
				Attendees:    calendar.AttendeesToMaps(guests),
				Categories:   []string{"work"},
				Transparency: "transparent",
				Visibility:   "private",
			})
			require.NoError(t, err)

			var sent calendar.Event
			provider := mocks.NewMockProvider(t)
			provider.EXPECT().Close().Return(nil).Maybe()
			provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
				RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
					sent = *ev
					return ev, nil
				}).Once()
			f.register(t, calendar.AccountGoogle, provider)

			params := map[string]any{"id": stored.ID}
			for k, v := range tc.params {
				params[k] = v
			}
			resultOf(t, routeAndRead(t, Request{ID: 1, Method: tc.method, Params: params}, f.deps))

			assert.Equal(t, guests, sent.Attendees)
			require.NotNil(t, sent.Organizer)
			assert.Equal(t, organizer, *sent.Organizer)
			assert.Equal(t, []string{"work"}, sent.Categories)
			assert.Equal(t, "transparent", sent.Transparency)
			assert.Equal(t, "private", sent.Visibility)

			persisted, err := f.repo.GetEvent(context.Background(), stored.ID)
			require.NoError(t, err)
			assert.Equal(t, calendar.AttendeesToMaps(guests), persisted.Attendees)
			assert.Equal(t, "transparent", persisted.Transparency)
		})
	}
}

func TestEventUpdateReturnsTransparencyAndCategories(t *testing.T) {
	f := newIcsFixture(t, account.KindGoogle, false)
	start := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	stored, err := f.repo.UpsertEvent(context.Background(), repo.UpsertEventInput{
		CalendarID: "cal", UID: "free-1", RemoteID: "remote-1", Summary: "Focus",
		Start: start, End: start.Add(time.Hour),
		Categories: []string{"work"}, Transparency: "transparent",
	})
	require.NoError(t, err)

	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil).Maybe()
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			return ev, nil
		}).Once()
	f.register(t, calendar.AccountGoogle, provider)

	result := resultOf(t, routeAndRead(t, Request{ID: 1, Method: "events.update", Params: map[string]any{"id": stored.ID, "summary": "Deep work"}}, f.deps))

	assert.Equal(t, "transparent", result["transparency"])
	assert.Equal(t, []any{"work"}, result["categories"])
}
