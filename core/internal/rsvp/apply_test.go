package rsvp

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

func TestApplyKeysAllDayOccurrenceByItsWrittenDate(t *testing.T) {
	ctx := context.Background()
	client, err := repo.OpenMemory(ctx)
	require.NoError(t, err)
	r := repo.New(client)
	t.Cleanup(func() { _ = r.Close() })

	_, err = r.CreateAccount(ctx, repo.CreateAccountInput{
		ID: "acc", Kind: account.KindCaldav, DisplayName: "Acc",
		Settings: map[string]any{"username": "me@example.com"},
	})
	require.NoError(t, err)
	_, err = r.UpsertCalendar(ctx, repo.UpsertCalendarInput{ID: "cal", AccountID: "acc", RemoteID: "remote", Name: "Work"})
	require.NoError(t, err)
	master, err := r.UpsertEvent(ctx, repo.UpsertEventInput{
		CalendarID: "cal", UID: "series", RemoteID: "series", AllDay: true,
		Start:      time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
		End:        time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
		Recurrence: map[string]any{"rrule": []string{"FREQ=WEEKLY"}},
		Attendees:  []map[string]any{{"email": "me@example.com", "status": calendar.ResponseNeedsAction}},
	})
	require.NoError(t, err)

	var replied *calendar.Event
	provider := mocks.NewMockProvider(t)
	provider.EXPECT().Close().Return(nil)
	provider.EXPECT().UpdateEvent(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _ calendar.Calendar, ev *calendar.Event) (*calendar.Event, error) {
			replied = ev
			return ev, nil
		})
	factory := mocks.NewMockProviderFactory(t)
	factory.EXPECT().Kind().Return(calendar.AccountCalDAV)
	factory.EXPECT().Build(mock.Anything, mock.Anything, mock.Anything).Return(provider, nil)
	registry := calendar.NewRegistry()
	registry.Register(factory)

	written := time.Date(2026, 12, 21, 0, 0, 0, 0, time.FixedZone("CET", 3600))
	_, err = Apply(ctx, Stores{Repo: r, Registry: registry}, master.ID, "accept", written)

	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), replied.OriginalStart)
}
