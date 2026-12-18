package ipc

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duxlabs-dev/dux-calendar/core/ent/account"
)

// The shell gates its scope prompt and drag scope on this flag, so it must
// match the check handleEventUpdate and deleteEventSeries apply.
func TestCalendarsListPublishesOccurrenceEditCapability(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind account.Kind
		want bool
	}{
		{"local", account.KindLocal, true},
		{"caldav", account.KindCaldav, true},
		{"google", account.KindGoogle, false},
		{"microsoft", account.KindMicrosoft, false},
		{"evolution", account.KindEvolution, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newIcsFixture(t, tc.kind, false)
			out := routeAndRead(t, Request{ID: 1, Method: "calendars.list"}, f.deps)
			require.Nil(t, out["error"], "unexpected error: %v", out["error"])

			raw, ok := out["result"].([]any)
			require.True(t, ok)
			require.Len(t, raw, 1)
			entry := raw[0].(map[string]any)
			assert.Equal(t, tc.want, entry["supportsOccurrenceEdit"])
		})
	}
}
